// Package fgaauthz evaluates OpenFGA models in-process.
package fgaauthz

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	openfgav1 "github.com/openfga/api/proto/openfga/v1"
	"github.com/openfga/language/pkg/go/transformer"
	"github.com/openfga/openfga/pkg/server"
	"github.com/openfga/openfga/pkg/storage/migrate"
	"github.com/openfga/openfga/pkg/storage/sqlcommon"
	"github.com/openfga/openfga/pkg/storage/sqlite"
	_ "modernc.org/sqlite" // database/sql driver for the in-memory keeper connection

	"github.com/jakekiernan/authz-bench/internal/authz"
	"github.com/jakekiernan/authz-bench/internal/domains"
	"github.com/jakekiernan/authz-bench/internal/rebac"
)

const writeBatch = 1000

var storeSeq atomic.Uint64

// Engine is one OpenFGA store loaded with a domain snapshot.
type Engine struct {
	domain  string
	srv     *server.Server
	keeper  *sql.DB
	storeID string
	modelID string
}

// Name returns "openfga".
func (e *Engine) Name() string { return "openfga" }

// Close releases the in-process OpenFGA server and the SQLite keeper connection.
func (e *Engine) Close() {
	if e == nil {
		return
	}
	if e.srv != nil {
		e.srv.Close()
		e.srv = nil
	}
	if e.keeper != nil {
		if err := e.keeper.Close(); err != nil {
			e.keeper = nil
			return
		}
		e.keeper = nil
	}
}

// Check denies unknown actions. OpenFGA Check errors fail closed.
func (e *Engine) Check(ctx context.Context, q authz.Query) (bool, error) {
	if q.Domain != e.domain {
		return false, fmt.Errorf("openfga engine loaded for %s, query domain %s", e.domain, q.Domain)
	}
	req, err := domains.RebacCheck(domains.Query{
		Domain: q.Domain, Principal: q.Principal, Action: q.Action, Resource: q.Resource,
	})
	if err != nil {
		return false, nil
	}
	resp, err := e.srv.Check(ctx, &openfgav1.CheckRequest{
		StoreId:              e.storeID,
		AuthorizationModelId: e.modelID,
		TupleKey: &openfgav1.CheckRequestTupleKey{
			User:     req.Subject.String(),
			Relation: req.Relation,
			Object:   req.Object.String(),
		},
	})
	if err != nil {
		return false, err
	}
	return resp.GetAllowed(), nil
}

// Load writes the domain model and tuples into an in-process OpenFGA server.
// SQLite in-memory is used because the memory datastore Write scans every
// existing tuple and does not finish a 500k load in reasonable time.
// Check query cache stays off so warm numbers are evaluation, not a hit.
func Load(ctx context.Context, w domains.World, domain, policyDir string) (*Engine, error) {
	modelFile, tuples, err := domainTuples(w, domain)
	if err != nil {
		return nil, err
	}
	src, err := os.ReadFile(filepath.Join(policyDir, modelFile))
	if err != nil {
		return nil, err
	}
	model, err := transformer.TransformDSLToProto(string(src))
	if err != nil {
		return nil, fmt.Errorf("openfga model %s: %w", modelFile, err)
	}

	uri := fmt.Sprintf("file:authzbench%d?mode=memory&cache=shared", storeSeq.Add(1))
	// Shared in-memory SQLite disappears when the last connection closes.
	// Keep one connection open across migrate and the datastore.
	keeper, err := sql.Open("sqlite", uri)
	if err != nil {
		return nil, err
	}
	if err := keeper.Ping(); err != nil {
		closeKeeper(keeper)
		return nil, err
	}
	if err := migrate.RunMigrations(migrate.MigrationConfig{
		Engine:      "sqlite",
		URI:         uri,
		Timeout:     30 * time.Second,
		PingTimeout: 5 * time.Second,
	}); err != nil {
		closeKeeper(keeper)
		return nil, fmt.Errorf("openfga migrate: %w", err)
	}
	ds, err := sqlite.New(uri, sqlcommon.NewConfig(sqlcommon.WithMaxTuplesPerWrite(writeBatch)))
	if err != nil {
		closeKeeper(keeper)
		return nil, err
	}

	// Match the in-repo ReBAC max depth so a deep Drive walk fails closed
	// at the same bound instead of OpenFGA's default of 25.
	srv, err := server.NewServerWithOpts(
		server.WithDatastore(ds),
		server.WithCheckQueryCacheEnabled(false),
		server.WithResolveNodeLimit(128),
	)
	if err != nil {
		ds.Close()
		closeKeeper(keeper)
		return nil, err
	}

	store, err := srv.CreateStore(ctx, &openfgav1.CreateStoreRequest{Name: domain})
	if err != nil {
		srv.Close()
		closeKeeper(keeper)
		return nil, err
	}
	written, err := srv.WriteAuthorizationModel(ctx, &openfgav1.WriteAuthorizationModelRequest{
		StoreId:         store.GetId(),
		SchemaVersion:   model.GetSchemaVersion(),
		TypeDefinitions: model.GetTypeDefinitions(),
		Conditions:      model.GetConditions(),
	})
	if err != nil {
		srv.Close()
		closeKeeper(keeper)
		return nil, err
	}

	keys, err := tupleKeys(tuples)
	if err != nil {
		srv.Close()
		closeKeeper(keeper)
		return nil, err
	}
	for i := 0; i < len(keys); i += writeBatch {
		end := i + writeBatch
		if end > len(keys) {
			end = len(keys)
		}
		_, err := srv.Write(ctx, &openfgav1.WriteRequest{
			StoreId: store.GetId(),
			Writes:  &openfgav1.WriteRequestWrites{TupleKeys: keys[i:end]},
		})
		if err != nil {
			srv.Close()
			closeKeeper(keeper)
			return nil, fmt.Errorf("openfga write: %w", err)
		}
	}

	return &Engine{
		domain:  domain,
		srv:     srv,
		keeper:  keeper,
		storeID: store.GetId(),
		modelID: written.GetAuthorizationModelId(),
	}, nil
}

func closeKeeper(db *sql.DB) {
	if db == nil {
		return
	}
	if err := db.Close(); err != nil {
		return
	}
}

func domainTuples(w domains.World, domain string) (string, []rebac.Tuple, error) {
	switch domain {
	case domains.Drive:
		tuples, err := domains.DriveTuples(w.Drive)
		return "drive.fga", tuples, err
	case domains.SaaS:
		tuples, err := domains.SaaSTuples(w.SaaS)
		return "saas.fga", tuples, err
	case domains.Codehost:
		tuples, err := domains.CodeTuples(w.Codehost)
		return "codehost.fga", tuples, err
	default:
		return "", nil, fmt.Errorf("unknown domain %q", domain)
	}
}

func tupleKeys(tuples []rebac.Tuple) ([]*openfgav1.TupleKey, error) {
	seen := make(map[string]struct{}, len(tuples))
	out := make([]*openfgav1.TupleKey, 0, len(tuples))
	for _, t := range tuples {
		if err := t.Validate(); err != nil {
			return nil, err
		}
		id := t.String()
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, &openfgav1.TupleKey{
			Object:   t.Object.String(),
			Relation: t.Relation,
			User:     t.Subject.String(),
		})
	}
	return out, nil
}
