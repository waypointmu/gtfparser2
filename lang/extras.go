package lang

import "github.com/waypointmu/gtfparser2/v2/perm"

// State of the additions: platform variables (platform.go), per-module storage
// (storage.go), /ondone (ondone.go), /unload (unload.go) and reading typed
// lines (readline.go).

type extrasState struct {
	store Storage
	quota int

	done     []*doneWait
	finished map[int]finished // ended processes and waiting scripts, by pid
	closed   map[int]finished // closed streams, by handle

	parents   map[FileID]map[FileID]bool   // who loaded a file; 0 is not a script
	fileRanks map[FileID]int               // rank of the latest load
	loaders   map[FileID][]*perm.Principal // every distinct authority that loaded it
	tokens    map[string]FileID            // /loaded and load-once marks

	reads []*typedRead
}

func (in *Interp) registerExtras() {
	in.registerPlatform()
	in.registerStorage()
	in.command0("ondone", in.ondone)
	in.command0("unload", in.unloadCommand)
}

// A user's own ondone or unload raises no CONFLICT (PROP-00).
func init() {
	quietRedefine["ondone"], quietRedefine["unload"] = true, true
}
