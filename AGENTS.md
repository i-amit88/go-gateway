# Go Gateway Learning Workflow

Use `go-gateway-build-plan.md` and the current code to choose the next unfinished, actionable checklist item. Keep each lesson focused on one small change. Start with a working first pass, then teach improvements and verification as separate steps when practical.

## `next`

- Identify the next checklist item and list the Go concepts needed for it.
- Explain the problem this step solves, what the gateway does today, and what it should do afterward.
- Explain each relevant Go concept in plain language, including what it does, where it appears in this change, and why it fits.
- Walk through the request or data flow in order. Show what each step receives, returns, and passes to the next step. Explain the important failure behavior and identify any work deferred to a later checklist item. Use a concrete example when it helps.
- Give a file-by-file change list. For each file, say whether to create or edit it, identify the relevant functions or types, and describe what to add or change. Explain why each change belongs in that file. End with a verification example and what the result proves.
- Stop after the overview. Wait for `next impl` before providing implementation code.

## `next impl`

- Continue the item covered by the most recent `next`. If there is no earlier overview in the chat, choose the next actionable item from the plan and briefly identify it.
- Follow the same file order as the overview. Show the exact code to add or replace, including imports when needed, and name the insertion point for each edit. Use the repository's existing interfaces and conventions.
- Explain briefly what the code uses, what each important piece does, and why it fits this change.
- Include a test command or a small manual check and the expected result.

Both keywords are for guided learning. Leave code edits to the user unless they explicitly ask you to make the edits. Mark a checklist item complete once the implementation and the item's relevant checks have been verified.
