# D · Compatibility

## D-10 · Where does the change apply?

Check actual Prefix skip semantics, Postfix replacement, Transpiler matches and XPath selection against the intended scope. Verify patch parameters against the target signature. For IL rewrites check stack balance, branch labels and the no-match path.

- Bad when only one building is targeted: `/Defs/ThingDef/costList`
- Better for a unique target in this example: `/Defs/ThingDef[defName="Demo_Turret"]/costList`

Check match count and final values. Check that each added value is of the kind its field takes, and that it agrees with the mod's own description. A deliberately global policy needs a different test.

## D-11 · What survives composition?

Follow actual patch order and shared state. For optional references, find a supported combination where the consumer loads and no provider exists. Check folder selection, inherited definitions and patch stages against the target build. Keep package IDs separate from display names.

- Bad for an additive bonus: `result = 5;`
- Better if the contract requires adding five to the incoming value: `result += 5;`

Test an incoming result of seven. Check later overwrites and double application. Similar names or a common patch target alone cannot establish conflict.

If a patch widens execution, count affected callers (A). If a hook commits early, check upstream retry paths (C).
