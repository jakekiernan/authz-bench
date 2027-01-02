package domains

import "math/rand/v2"

// ScaleSize grows Drive until the tuple count is near target. SaaS and
// Codehost stay at DemoSize so the curve isolates Drive graph growth.
func ScaleSize(targetTuples int) Size {
	if targetTuples < 50 {
		targetTuples = 50
	}
	docs := targetTuples / 3
	if docs < 8 {
		docs = 8
	}
	folders := docs / 2
	if folders < 4 {
		folders = 4
	}
	users := docs / 10
	if users < 8 {
		users = 8
	}
	groups := docs / 20
	if groups < 2 {
		groups = 2
	}
	s := DemoSize()
	s.DriveUsers = users
	s.DriveFolders = folders
	s.DriveDocs = docs
	s.DriveGroups = groups
	s.DriveDepth = 6
	return s
}

const scaleMaxDepth = 16

// GenerateScale builds a Drive world near targetTuples with folder depth
// capped at scaleMaxDepth so ReBAC and OpenFGA stay inside their rewrite limits.
func GenerateScale(seed uint64, targetTuples int) World {
	size := ScaleSize(targetTuples)
	w := Generate(seed, size)
	w.Drive = generateDriveCapped(rng(seed), size, scaleMaxDepth)
	return w
}

func generateDriveCapped(r *rand.Rand, size Size, maxDepth int) DriveWorld {
	w := generateDrive(r, size)
	depth := make(map[string]int, len(w.Folders))
	for i := range w.Folders {
		if i == 0 {
			w.Folders[i].Parent = ""
			depth[w.Folders[i].ID] = 0
			continue
		}
		window := size.DriveDepth
		if window < 1 {
			window = 1
		}
		lo := i - window
		if lo < 0 {
			lo = 0
		}
		parent := w.Folders[lo+r.IntN(i-lo)]
		if depth[parent.ID]+1 > maxDepth {
			w.Folders[i].Parent = ""
			depth[w.Folders[i].ID] = 0
			continue
		}
		w.Folders[i].Parent = parent.ID
		depth[w.Folders[i].ID] = depth[parent.ID] + 1
	}
	return w
}

// DriveEntityCount is users + groups + folders + documents.
func DriveEntityCount(w DriveWorld) int {
	return len(w.Users) + len(w.Groups) + len(w.Folders) + len(w.Documents)
}
