package analyze

import "github.com/ToumanLin/RimArcho/internal/xdoc"

// SetVerify makes every later simulation evaluate each XPath with both evaluators and hand
// the two results to f (nil: off); the simulation follows the engine's. An expression
// outside the subset comes with an error IsNotFast knows.
func SetVerify(f func(expr string, one bool, got, want []xdoc.Ref, gotErr, wantErr error)) {
	testVerify = f
}

// SetEngineOnly sends every XPath of later simulations to the engine.
func SetEngineOnly(on bool) { testEngineOnly = on }

// IsNotFast reports whether a verify error means "outside the subset".
func IsNotFast(err error) bool { return err == errNotFast }

// AllXPaths is what SetVerifyAll counted.
type AllXPaths struct {
	Files, Distinct        int
	CompileErrors          int // the engine refuses the expression
	Own, Keyed, EngineOnly int // by which evaluator answers it in a check
	TooSlow                int // the engine went past EngineSteps: not compared
	Disagree               []string
}

// EngineSteps bounds the engine's side of SetVerifyAll's comparisons.
const EngineSteps = 300_000_000

// SetVerifyAll makes later simulations, when their last operation has run, evaluate every
// <xpath> written in the Patches folders under root (any game version's, loaded or not)
// with the document's own evaluator, or the index and the engine, and with the engine
// alone on the final document, and count into res ("" : off).
func SetVerifyAll(root string, res *AllXPaths) {
	if root == "" {
		testAfterSim = nil
		return
	}
	testAfterSim = func(s *sim) {
		seen := map[string]bool{}
		res.Files = eachXPath(root, func(_, x string) { seen[x] = true })
		res.Distinct = len(seen)
		same := func(a, b []xdoc.Ref) bool {
			if len(a) != len(b) {
				return false
			}
			for i := range a {
				if a[i] != b[i] {
					return false
				}
			}
			return true
		}
		for x := range seen {
			e, err := s.compile(x)
			if err != nil {
				res.CompileErrors++
				continue
			}
			var got []xdoc.Ref
			var gerr error
			f := s.fastOf(x)
			p := s.plan(x)
			switch {
			case f != nil:
				res.Own++
				got, gerr = s.doc.SelectFast(f, false, 0)
			case s.usable(p):
				res.Keyed++
				got, gerr = s.keyedSelect(p, false)
			default:
				res.EngineOnly++
				continue
			}
			want, werr := s.doc.SelectLimit(e, s.doc.Root(), false, EngineSteps)
			if werr == xdoc.ErrSteps {
				res.TooSlow++
				continue
			}
			if (gerr != nil) != (werr != nil) || !same(got, want) {
				res.Disagree = append(res.Disagree, x)
			}
		}
	}
}
