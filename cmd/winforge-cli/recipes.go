package main

import (
	"fmt"
	"strings"

	"github.com/Sebas1705/WinForge/internal/cliout"
	"github.com/Sebas1705/WinForge/internal/exitcode"
	"github.com/Sebas1705/WinForge/internal/localrecipes"
)

// recipesDoc is the --json document of `recipes`: the envelope and
//
//	dir        the folder the recipes are read from
//	recipes[]  {id, file, sha256, state, problem?, description?, admin?, after?, check?, powershell?};
//	           state is approved | unapproved | changed | invalid. check and powershell are only
//	           filled by `recipes show`.
type recipesDoc struct {
	cliout.Envelope
	Dir     string       `json:"dir"`
	Dirs    []string     `json:"dirs"`
	Recipes []recipeJSON `json:"recipes"`
}

type recipeJSON struct {
	ID          string   `json:"id"`
	File        string   `json:"file"`
	SHA256      string   `json:"sha256"`
	State       string   `json:"state"`
	Problem     string   `json:"problem,omitempty"`
	Description string   `json:"description,omitempty"`
	Admin       bool     `json:"admin,omitempty"`
	After       []string `json:"after,omitempty"`
	Check       string   `json:"check,omitempty"`
	PowerShell  string   `json:"powershell,omitempty"`
}

func recipeState(e localrecipes.Entry) string {
	switch {
	case e.Problem != "":
		return "invalid"
	case e.Approved:
		return "approved"
	case e.Stale:
		return "changed"
	}
	return "unapproved"
}

func toRecipeJSON(e localrecipes.Entry, full bool) recipeJSON {
	j := recipeJSON{ID: e.ID, File: e.File, SHA256: e.SHA256, State: recipeState(e), Problem: e.Problem}
	if e.Recipe != nil {
		j.Description, j.Admin, j.After = e.Recipe.Description, e.Recipe.Admin, e.Recipe.After
		if full {
			j.Check, j.PowerShell = e.Recipe.Check, e.Recipe.PowerShell
		}
	}
	return j
}

func (c *cmdCtx) recipesCmd(args []string) int {
	sub := "list"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	if c.d.recipes == nil {
		return c.fail(exitcode.Data, "no-recipes-dir", "the recipes folder is not available")
	}
	src, err := c.d.recipes()
	if err != nil {
		return c.fail(exitcode.Data, "no-recipes-dir", "the recipes folder is not available: "+err.Error())
	}
	switch sub {
	case "list":
		if len(args) != 0 {
			return c.usageErr("recipes list takes no arguments")
		}
		return c.recipesList(src)
	case "show":
		if len(args) != 1 {
			return c.usageErr("recipes show needs a recipe id")
		}
		return c.recipesShow(src, args[0])
	case "approve":
		if len(args) != 2 {
			return c.usageErr("recipes approve needs a recipe id and the SHA-256 shown by `recipes show`")
		}
		if err := src.Approve(args[0], args[1], c.cat); err != nil {
			return c.fail(exitcode.Failures, "not-approved", err.Error())
		}
		c.printf("approved %s (%s)\n", args[0], strings.ToLower(args[1]))
		return c.recipesAfterChange(src)
	case "revoke":
		if len(args) != 1 {
			return c.usageErr("recipes revoke needs a recipe id")
		}
		if err := localrecipes.Revoke(src.Approvals, args[0]); err != nil {
			return c.fail(exitcode.Data, "unwritable", err.Error())
		}
		c.printf("revoked %s\n", args[0])
		return c.recipesAfterChange(src)
	}
	return c.usageErr(fmt.Sprintf("unknown recipes command %q", sub))
}

// recipesAfterChange ends approve and revoke with the document of the new state.
func (c *cmdCtx) recipesAfterChange(src localrecipes.Sources) int {
	entries, err := src.Scan(c.cat)
	if err != nil {
		return c.fail(exitcode.Data, "unreadable", err.Error())
	}
	doc := &recipesDoc{Dir: src.Approvals, Dirs: src.Dirs, Recipes: []recipeJSON{}}
	for _, e := range entries {
		doc.Recipes = append(doc.Recipes, toRecipeJSON(e, false))
	}
	return c.done(exitcode.OK, "", "", &doc.Envelope, doc)
}

func (c *cmdCtx) recipesList(src localrecipes.Sources) int {
	entries, err := src.Scan(c.cat)
	if err != nil {
		return c.fail(exitcode.Data, "unreadable", err.Error())
	}
	doc := &recipesDoc{Dir: src.Approvals, Dirs: src.Dirs, Recipes: []recipeJSON{}}
	for _, e := range entries {
		j := toRecipeJSON(e, false)
		doc.Recipes = append(doc.Recipes, j)
		id := e.ID
		if id == "" {
			id = "(no id)"
		}
		line := fmt.Sprintf("%-32s %-10s %s", id, j.State, e.File)
		if e.Problem != "" {
			line += "  - " + e.Problem
		}
		c.printf("%s\n", line)
	}
	if len(entries) == 0 {
		c.printf("no local recipes in %s\n", strings.Join(src.Dirs, ", "))
	}
	return c.done(exitcode.OK, "", "", &doc.Envelope, doc)
}

func (c *cmdCtx) recipesShow(src localrecipes.Sources, id string) int {
	entries, err := src.Scan(c.cat)
	if err != nil {
		return c.fail(exitcode.Data, "unreadable", err.Error())
	}
	for _, e := range entries {
		if e.ID != id {
			continue
		}
		j := toRecipeJSON(e, true)
		c.printf("id:          %s\nstate:       %s\nfile:        %s\nsha256:      %s\ndescription: %s\nadmin:       %v\nafter:       %s\n",
			id, j.State, e.File, e.SHA256, j.Description, j.Admin, strings.Join(j.After, ", "))
		if j.Problem != "" {
			c.printf("problem:     %s\n", j.Problem)
		}
		if j.Check != "" {
			c.printf("\n--- check (exit 0 = nothing to do) ---\n%s\n", strings.TrimRight(j.Check, "\n"))
		}
		if j.PowerShell != "" {
			c.printf("\n--- powershell ---\n%s\n", strings.TrimRight(j.PowerShell, "\n"))
		}
		if j.State != "approved" && j.Problem == "" {
			c.printf("\nTo allow exactly this file to run:  winforge-cli recipes approve %s %s\n", id, e.SHA256)
		}
		doc := &recipesDoc{Dir: src.Approvals, Dirs: src.Dirs, Recipes: []recipeJSON{j}}
		return c.done(exitcode.OK, "", "", &doc.Envelope, doc)
	}
	return c.fail(exitcode.Usage, "unknown-recipe", fmt.Sprintf("no local recipe %q in %s", id, strings.Join(src.Dirs, ", ")))
}
