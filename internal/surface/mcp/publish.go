package mcp

// Publishing the user's own Mod (13 §4.4). A call previews; only confirm=true with the
// preview's token uploads, and Archo Monitor's release has no tool.
func publishTools() []tool {
	return []tool{reg("publish_mod", false, true, descPublishMod, PublishModArgv).section(secWorkshop).allOnly()}
}

// PublishModIn is publish_mod.
type PublishModIn struct {
	Env               string  `json:"env,omitempty" jsonschema:"Game Config (default: current)"`
	Mod               string  `json:"mod" jsonschema:"absolute Mod folder path, or a mod reference"`
	NewItem           bool    `json:"new_item,omitempty" jsonschema:"first publish: create the item"`
	Item              string  `json:"item,omitempty" jsonschema:"update this item id (default: the Mod's)"`
	Note              string  `json:"note,omitempty" jsonschema:"change note"`
	Visibility        string  `json:"visibility,omitempty" jsonschema:"public, unlisted, private or friends"`
	DescriptionFile   string  `json:"description_file,omitempty" jsonschema:"absolute path, Steam BBCode"`
	DescriptionZhFile string  `json:"description_zh_file,omitempty" jsonschema:"the same in Simplified Chinese"`
	DescriptionKoFile string  `json:"description_ko_file,omitempty" jsonschema:"the same in Korean"`
	ImageFile         string  `json:"image_file,omitempty" jsonschema:"absolute path of the page image"`
	Exclude           StrList `json:"exclude,omitempty" jsonschema:"paths in the Mod to leave out"`
	Show              string  `json:"show,omitempty" jsonschema:"one part in full: files, left-out, warnings, description, description-zh, description-ko or note"`
	Page              int     `json:"page,omitempty" jsonschema:"page of show"`
	DryRun            bool    `json:"dry_run,omitempty" jsonschema:"only preview, also with confirm"`
	Confirm           bool    `json:"confirm,omitempty" jsonschema:"publish; only after the user approved the preview"`
	Token             string  `json:"token,omitempty" jsonschema:"that preview's token"`
}

// PublishModArgv maps publish_mod to workshop publish.
func PublishModArgv(in PublishModIn) []string {
	b := argv("workshop", "publish").flag("new-item", in.NewItem).str("item", in.Item).str("note", in.Note).str("visibility", in.Visibility).
		str("description", in.DescriptionFile).str("description-zh", in.DescriptionZhFile).str("description-ko", in.DescriptionKoFile).str("preview", in.ImageFile)
	for _, p := range in.Exclude {
		b.str("exclude", p)
	}
	return b.str("show", in.Show).num("page", in.Page).flag("dry-run", in.DryRun).flag("yes", in.Confirm).str("token", in.Token).pos(in.Mod).a
}
