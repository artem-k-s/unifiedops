# ADR-0013: Auto-Generated Organisation Documentation

- Status: Proposed; implementation pending
- Date: 2026-12-25

## Context

MSPs and internal IT teams maintain infrastructure documentation manually, so it is always stale. UnifiedOps already
holds the links between assets and their sources of truth, which makes generation possible.

## Decision

- Documentation for each organisation is generated from the canonical asset registry and provider reads, in Markdown,
  stored in a git repository per organisation (versioning, diff, rollback).
- Publication uses existing tools (MkDocs offline, or BookStack when an editor is required). No custom wiki engine.
- Three content classes are explicitly separated: **fact** (source + observation time), **AI proposal** (labeled,
  with citations), **human-approved instruction** (author, date, version). Automated regeneration never overwrites
  approved instructions.
- Each document carries `generated_at`, sources and a validity period; stale sections are marked, not deleted.
- Documentation is a permitted RAG context subject to the AI policy; secrets never enter documentation.

## Consequences

- Information architecture stays in UnifiedOps as links and metadata; deep CMDB data stays in GLPI/iTop/NetBox.
- Documentation becomes an auditable artefact and a deliverable for clients and management.
- Generation failures are visible as missing/stale sections, never as empty "all good" documents.
