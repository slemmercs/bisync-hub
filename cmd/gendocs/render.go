package main

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
)

func renderFrontMatter(buf *bytes.Buffer) {
	buf.WriteString(`---
layout: default
title: Technical Reference
nav_order: 8
description: "Auto-generated technical reference for settings, API models, and MCP tools."
has_toc: true
---

# Technical & Settings Reference
{: .no_toc }

*Auto-generated directly from source code AST (` + "`internal/models/`" + `, ` + "`internal/profiles/`" + `, ` + "`internal/mcp/`" + `).*
{: .fs-3 .text-grey-dk-000 }

<div class="hero-badges">
  <span class="badge-online">● Source AST Synchronized</span>
  <span class="badge-indigo">Go 1.26</span>
  <span class="badge-indigo">Zero Drift CI Guaranteed</span>
</div>

---

## Table of Contents
{: .no_toc .text-delta }

1. TOC
{:toc}

---

## How Configuration Works & Common Gotchas

Settings resolve in four layers — later layers override earlier ones:

` + "```mermaid" + `
flowchart LR
  G["bisync.env<br/>GlobalDefaults"] --> P["Profile.flags<br/>(nil = inherit)"] --> E["ExecutionOverrides<br/>(--dry-run / --resync / --force)"] --> R["ResolvedFlags<br/>(Executed Command)"]
` + "```" + `

### Minimal ` + "`bisync.env`" + ` Starter

` + "```ini" + `
# Required on Docker (entrypoint defaults to /data); leave commented on bare metal
# ALLOWED_LOCAL_ROOTS=/data

# Abort sync if pending deletions exceed this percentage (0–100)
GLOBAL_MAX_DELETE=10

# Require RCLONE_TEST canary files on both sides before mutating data
CANARY_VALIDATION=true

# Restrict MCP AI server to read-only inspection tools
MCP_READ_ONLY=false
` + "```" + `

### Common Gotchas

{: .warning }
> - **` + "`ALLOWED_LOCAL_ROOTS`" + ` on bare metal vs Docker:** Leave it commented out on bare-metal workstations unless you want to restrict local paths to specific parent directories. In Docker, the container defaults to ` + "`/data`" + ` so local binds stay jailed inside the mounted volume.
> - **` + "`max_delete`" + ` is a percentage, not a file count:** Setting ` + "`GLOBAL_MAX_DELETE=10`" + ` aborts a sync if more than **10%** of files would be deleted — not 10 files. On small folders (e.g., 5 files), deleting 1 file is 20% and triggers the safeguard.
> - **` + "`ProfileFlags`" + ` uses ` + "`nil`" + ` for inheritance:** In JSON profiles, omitting a pointer field (or setting it to ` + "`null`" + `) inherits ` + "`GlobalDefaults`" + `. Setting an explicit value (` + "`false`" + `, ` + "`0`" + `) overrides the global default.
> - **` + "`review_mode`" + ` vs ` + "`max_delete`" + `:** ` + "`max_delete`" + ` is a hard safety abort threshold; ` + "`review_mode`" + ` (` + "`deletions`" + `, ` + "`conflicts`" + `, ` + "`all`" + `) pauses the sync for interactive diff approval before mutations execute.
> - **` + "`ResolvedFlags`" + ` is read-only:** It represents the effective runtime payload compiled right before executing ` + "`rclone bisync`" + ` — you configure ` + "`GlobalDefaults`" + ` and ` + "`ProfileFlags`" + `, not ` + "`ResolvedFlags`" + `.

---
`)
}

func renderGlobalConfig(buf *bytes.Buffer, docs []StructDoc) {
	buf.WriteString("\n## Global System Configuration\n\n")
	buf.WriteString("Global settings define defaults and engine behavior across all synchronization workloads.\n\n")

	for _, doc := range docs {
		buf.WriteString(fmt.Sprintf("### `%s`\n\n", doc.Name))
		if doc.Description != "" {
			buf.WriteString(fmt.Sprintf("> %s\n\n", doc.Description))
		}
		buf.WriteString("| Setting Key | Type | Description |\n")
		buf.WriteString("| :--- | :--- | :--- |\n")
		for _, f := range doc.Fields {
			desc := f.Description
			if desc == "" {
				desc = "-"
			}
			cleanDesc := strings.ReplaceAll(desc, "\n", " ")
			buf.WriteString(fmt.Sprintf("| `%s` | `%s` | %s |\n", f.JSONKey, f.Type, cleanDesc))
		}
		buf.WriteString("\n---\n\n")
	}
}

func renderProfilePolicies(buf *bytes.Buffer, docs []StructDoc) {
	buf.WriteString("\n## Profile Workload Policies\n\n")
	buf.WriteString("Profile models govern path mappings, schedules, flag overrides, and failure thresholds.\n\n")

	for _, doc := range docs {
		buf.WriteString(fmt.Sprintf("### `%s`\n\n", doc.Name))
		if doc.Description != "" {
			buf.WriteString(fmt.Sprintf("> %s\n\n", doc.Description))
		}
		buf.WriteString("| Property Key | Type | Description |\n")
		buf.WriteString("| :--- | :--- | :--- |\n")
		for _, f := range doc.Fields {
			desc := f.Description
			if desc == "" {
				desc = "-"
			}
			cleanDesc := strings.ReplaceAll(desc, "\n", " ")
			buf.WriteString(fmt.Sprintf("| `%s` | `%s` | %s |\n", f.JSONKey, f.Type, cleanDesc))
		}
		buf.WriteString("\n---\n\n")
	}
}

func renderMCPTools(buf *bytes.Buffer, tools []MCPToolDoc) {
	buf.WriteString("\n## Model Context Protocol (MCP) AI Tools\n\n")
	buf.WriteString(fmt.Sprintf("Bisync Hub exposes **%d native operational tools** for AI agents (Claude, Cursor, Cline):\n\n", len(tools)))

	sort.Slice(tools, func(i, j int) bool {
		return tools[i].Name < tools[j].Name
	})

	buf.WriteString("| Tool Identifier | Guard | Description |\n")
	buf.WriteString("| :--- | :---: | :--- |\n")
	for _, tool := range tools {
		guard := classifyMCPToolGuard(tool)
		buf.WriteString(fmt.Sprintf("| `%s` | %s | %s |\n", tool.Name, guard, tool.Description))
	}

	buf.WriteString("\n### Tool Parameter Specifications\n\n")
	for _, tool := range tools {
		if len(tool.Parameters) == 0 {
			continue
		}
		buf.WriteString(fmt.Sprintf("#### `%s`\n\n", tool.Name))
		buf.WriteString("| Parameter | Type | Required | Description |\n")
		buf.WriteString("| :--- | :--- | :---: | :--- |\n")
		for _, p := range tool.Parameters {
			req := "No"
			if p.Required {
				req = "**Yes**"
			}
			pDesc := p.Description
			if pDesc == "" {
				pDesc = "-"
			}
			buf.WriteString(fmt.Sprintf("| `%s` | `%s` | %s | %s |\n", p.Name, p.Type, req, pDesc))
		}
		buf.WriteString("\n")
	}
}

func classifyMCPToolGuard(tool MCPToolDoc) string {
	if tool.Confirmation {
		return "**Confirmation Ticket**"
	}
	name := tool.Name
	switch {
	case strings.Contains(name, "explore") || strings.Contains(name, "copy") || strings.Contains(name, "move"):
		return "Jail-Confined"
	case strings.Contains(name, "create_") || strings.Contains(name, "update_") || strings.Contains(name, "mkdir") || strings.Contains(name, "hasher_command"):
		return "Mutating"
	default:
		return "Read-Only"
	}
}
