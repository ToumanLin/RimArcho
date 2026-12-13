package view

// Tip is a short usage hint for the start-up screen and loading cards: a problem, then
// how to solve it. It names real keys and labels and never asks for a command (16 §3.1).
type Tip struct {
	Text string `json:"text"`
	When string `json:"when"`
}

// Tips returns hints in the selected interface language.
// When is "any" for general hints, or "first" for the hints about the guide itself, which
// only the guide's loading card shows.
func Tips() []Tip {
	return []Tip{
		{Text: T("Want an earlier list back? Shift+H in the list editor shows saved and launched ones."), When: "any"},
		{Text: T("Which Mod is broken? Press t to stage half, then test. 3, then Shift+T puts them back."), When: "any"},
		{Text: T("Prefer commands? Press : to run archo commands. Tab completes them."), When: "any"},
		{Text: T("Will the next launch work? Diagnostics lists what to fix first."), When: "any"},
		{Text: T("Too many errors? Choose by Mod in Game log to see which Mods have the most."), When: "any"},
		{Text: T("Could Mod updates break a long colony? A pack keeps its Mods' versions fixed."), When: "any"},
		{Text: T("Will a save still load? Saves checks it against its list and says what would be lost."), When: "any"},
		{Text: T("Is a Mod only on GitHub? Paste its address in Add a subscription to follow updates."), When: "any"},
		{Text: T("Can't explain an error? An AI agent can look into it through RimArcho's MCP tools."), When: "any"},
		{Text: T("Want to share your list? Export in All lists can copy it as a share code."), When: "any"},
		{Text: T("Which Mod is some text from? Search files looks inside the Mods in your list."), When: "any"},
		{Text: T("Have a save but not its list? Make a list in Saves uses the save's Mods."), When: "any"},
		{Text: T("Did sort put a Mod in the wrong place? Press r on it in the list editor to add a rule."), When: "any"},
		{Text: T("Do two Mods change the same look? Open Looks in the list editor to choose one."), When: "any"},
		{Text: T("Coming from RimSort, RimCrow, RimPy or RimStack? Import in the sidebar moves your lists."), When: "any"},
		{Text: T("Tick several detected games in the guide to add them together."), When: "first"},
		{Text: T("Choose the game's current list in the guide to start with your enabled Mods."), When: "first"},
		{Text: T("In the guide, open a pack file or paste a Steam Workshop collection link."), When: "first"},
	}
}
