package mcp

import "fmt"

// Texture optimisation (10 §2). optimize writes into mods' folders and clean deletes files there (only
// RimArcho's own DDS), so the tool is marked destructive. Downloading the encoder is not a
// tool: RimArcho only goes online when the player asks (02 §1).
func textureTools() []tool {
	return []tool{
		reg("manage_textures", false, true, descTextures, TexturesArgv).section(secLooks).reads("action", "status", "cache").allOnly(),
	}
}

// TexturesIn is manage_textures.
type TexturesIn struct {
	Env    string  `json:"env,omitempty" jsonschema:"Game Config (default: current)"`
	Action string  `json:"action" jsonschema:"status, optimize, clean, cache, cache_clean"`
	Refs   StrList `json:"refs,omitempty" jsonschema:"the mods (#id, pkg:…); or plan / all"`
	Plan   bool    `json:"plan,omitempty" jsonschema:"the current plan's mods"`
	All    bool    `json:"all,omitempty" jsonschema:"every installed mod"`
	Scale  int     `json:"scale,omitempty" jsonschema:"status, optimize: scale down to this percent (20 25 40 50 60 75 80); 0 = full size"`
	Force  bool    `json:"force,omitempty" jsonschema:"optimize: also those up to date"`
	DryRun bool    `json:"dry_run,omitempty" jsonschema:"change nothing, report"`
	Tests  bool    `json:"tests,omitempty" jsonschema:"cache_clean: the test runs'"`
}

// TexturesArgv maps manage_textures to archo textures.
func TexturesArgv(in TexturesIn) []string {
	act := in.Action
	switch act {
	case "cache", "cache_clean":
		if act == "cache" {
			return argv("textures", "cache").a
		}
		return argv("textures", "cache", "clean").flag("tests", in.Tests).flag("dry-run", in.DryRun).a
	case "optimize", "clean", "status":
	default:
		act = "status"
	}
	b := argv("textures", act)
	for _, r := range in.Refs {
		b.pos(r)
	}
	b.flag("plan", in.Plan).flag("all", in.All)
	if in.Scale > 0 && in.Scale < 100 && act != "clean" {
		b.str("scale", fmt.Sprint(in.Scale))
	}
	if act == "optimize" {
		b.flag("force", in.Force)
	}
	if act != "status" {
		b.flag("dry-run", in.DryRun)
	}
	return b.a
}
