package lang

// /load -lib name -protect level[:lane] (LANE-65..69) and /load -jail
// [-world name] [-grant a,b] [-expose a,b] (JAIL-01, GRANT-03).

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

type loadSpec struct {
	lib, protect  string
	jail          bool
	world         string
	grants, share []string
	quiet, once   bool
	silent        bool
}

// laneOptions reads /load's options; ok is false if it has none of these, or
// if they are badly formed (err says why).
func laneOptions(args string) (s loadSpec, file string, ok bool, err string) {
	rest := strings.TrimSpace(args)
	for strings.HasPrefix(rest, "-") {
		var word string
		word, rest = optionWord(rest)
		value := func() string {
			var v string
			if rest == "" {
				err = word + " needs a value"
				return ""
			}
			v, rest = optionWord(rest)
			return v
		}
		list := func() []string {
			return strings.FieldsFunc(value(), func(r rune) bool { return r == ',' || r == ' ' })
		}
		switch word {
		case "-q":
			s.quiet = true
		case "-s":
			s.silent = true
		case "-o":
			s.once = true
		case "-lib":
			s.lib, ok = value(), true
		case "-protect":
			s.protect, ok = value(), true
		case "-jail":
			s.jail, ok = true, true
		case "-world":
			s.world, ok = value(), true
		case "-grant":
			s.grants, ok = append(s.grants, list()...), true
		case "-expose":
			s.share, ok = append(s.share, list()...), true
		default:
			if ok {
				err = "invalid option " + word
			}
			return s, "", ok, err
		}
	}
	switch {
	case !ok || err != "":
	case s.protect != "" && s.lib == "":
		err = "-protect needs -lib"
	case !s.jail && (s.world != "" || s.grants != nil || s.share != nil):
		err = "-world, -grant and -expose need -jail"
	case rest == "":
		err = "missing filename"
	}
	return s, rest, ok, err
}

func (in *Interp) loadWith(c *Call, s loadSpec, name string) Value {
	who := c.f.who
	if in.full() || in.loadsFull() {
		return Int(0)
	}
	fl, err := in.open(name, who)
	if err != nil {
		reason := loadError(name, err)
		in.raise(evLOADFAIL, name+" "+strings.TrimPrefix(reason, name+": "), func() {
			if in.newThrown("load", reason) {
				in.nextCheck = in.count
				return
			}
			in.reportIn("LOAD", "%s", reason)
		})
		return Int(0)
	}
	path := in.fileKey(fl.path)
	if s.jail {
		if s.world == "" {
			s.world = in.Here()
		}
		for j, p := range in.ext.jailFiles {
			if s.once && p == path && !j.Dead() && strings.EqualFold(j.World, s.world) {
				return Int(1)
			}
		}
	} else if in.skipsLoad(c, path, fl.who, s.once) {
		return Int(1)
	}
	var jail *perm.Jail
	if s.jail {
		sum := sha256.Sum256(fl.data)
		u := &perm.Unit{Origin: fl.path, Hash: hex.EncodeToString(sum[:]), World: s.world}
		if in.Policy.Gate == nil {
			in.Policy.Gate = &perm.Store{}
		}
		if fl.who, jail, err = in.Policy.NewJail(who, fl.who, perm.JailSpec{
			World: s.world, Grants: s.grants, Expose: s.share, Unit: u,
		}); err != nil {
			return c.err("%s", err)
		}
		in.noteUnit(u)
		// Loading a file again replaces what it made, as /load does outside a
		// jail: without this every trigger would run once more. A lane does
		// not remove what a higher one loaded.
		for old, p := range in.ext.jailFiles {
			if p == path && jail.Replaces(old) && in.ext.jailRanks[old] <= who.Rank() {
				in.UnloadJail(old)
			}
		}
	}
	if s.lib != "" {
		if s.protect != "" {
			err = in.Policy.LoadProtect(fl.who, s.lib, s.protect)
		} else {
			var dropped bool
			if dropped, err = in.Policy.DeclareLib(fl.who, s.lib); dropped {
				in.dropLib(s.lib, fl.who.Rank())
			}
		}
		if err != nil {
			return c.err("%s", err)
		}
		if s.protect != "" {
			in.dropLib(s.lib, fl.who.Rank())
			in.protectionChanged(fl.who)
		}
	}
	if jail != nil {
		in.jails = append(in.jails, jail)
		if in.ext.jailFiles == nil {
			in.ext.jailFiles, in.ext.jailRanks = map[*perm.Jail]string{}, map[*perm.Jail]int{}
		}
		in.ext.jailFiles[jail], in.ext.jailRanks[jail] = path, who.Rank()
	}
	pushed := in.pushLoad(fl, c.ret, s.quiet)
	if s.silent {
		pushed.load.silence()
	}
	if s.once {
		in.recordLoaded(path, fl.who)
	}
	if s.lib != "" {
		in.ownUnit(fl.path)
		in.ex.top().lib = s.lib
	}
	c.deferred = true
	return Value{}
}

// dropLib takes a library's name away from what a lower lane tagged with it
// (LANE-58).
func (in *Interp) dropLib(lib string, rank int) {
	warned := false
	for _, m := range in.numbered {
		if m.lib == lib && m.Principal.SelfRank() < rank {
			m.lib, warned = "", true
		}
	}
	for _, v := range in.vars {
		if v.lib == lib && v.owner != nil && v.owner.SelfRank() < rank {
			v.lib, warned = "", true
		}
	}
	if warned {
		in.reportIn("LOAD", "warning: library name %s taken back from a lower lane", lib)
	}
}

func (in *Interp) registerLaneLoad() {
	plain := in.cmdCell("load").builtin.fn
	load := func(c *Call) Value {
		s, file, ok, bad := laneOptions(c.Args)
		if !ok {
			return plain(c)
		}
		if in.restricted(c.f.who, 2) {
			return c.err("%s", errRestricted)
		}
		if bad != "" {
			return c.err("%s", bad)
		}
		return in.loadWith(c, s, file)
	}
	in.command0("load", load)
	in.command0("require", in.require(load))
}

// loadingLib is the library of the file now loading, which covers the files it
// loads too (LANE-65).
func (in *Interp) loadingLib() string {
	for i := len(in.ex.frames) - 1; i >= in.floor; i-- {
		if f := in.ex.frames[i]; f.load != nil {
			return f.lib
		}
	}
	return ""
}
