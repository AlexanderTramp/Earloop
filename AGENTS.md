# Earloop project guidance

Earloop uses Go and MyGo's native UI. Read `go.mod` for the pinned framework version; do not introduce web UI. New Go dependencies are allowed when they are the better choice over hand-written code; keep the MyGo version pinned unless the task is to upgrade it.

## MyGo skills

Skills are installed locally in `.agents/skills/`. Read the matching `SKILL.md` before work and its linked references when relevant.

- **Maintenance and tests:** start with `mygo-maintenance`. It governs element lifetimes, stable identity, input actions, background work and regression testing; it is not a visual design specification.
- **Existing screens, components, layout, feedback, accessibility and themes:** additionally use `mygo-components`. Reconcile the need against the official component inventory before composing a replacement by hand.
- **Animations and transitions:** use `mygo-motion` after choosing the component. Prefer built-in behavior; respect reduced motion and test with the tester's virtual clock.
- **Custom painting:** use `mygo-drawing` only when widgets, charts and SVG do not cover the need. Drawing callbacks paint only, with no I/O or state changes.
- **Runtime and headless test details:** use `mygo-usage`, which supplies the shared version and testing protocol referenced by the community skills.
- **Native platform modules:** use the bundled `mygo-native-modules` only when modifying those interfaces or platform implementations.

The bundled maintenance skill and pinned MyGo source take precedence over community examples for API and runtime behavior. Skills do not override the product requirements or authorize MyGo upgrades, broad rewrites, new colors or unrelated features.

## Practice UI conventions

The playback page and the focus practice share these rules; change them through the shared helpers (`dictationPrompt`, `dictationSecondary`, `listeningPrompt`, `practiceMethodMenu`), not one page alone.

- **Keep video visible.** When the media has a picture, show that video on both the playback page and the focus page in every practice mode; never fall back to the audio artwork. Focus practice opens with the video expanded. Complete blind listening hides only the sentence, not the picture.
- **One action row per task.** Primary and secondary actions (检查答案, 查看原句, 重新听写/重做本句, 加入复习) belong in the task's control row. Never put them inside the prompt text or on a second wrapped line.
- **Group by type, never interleave.** Keep icons together and text buttons together; an icon must not sit between two buttons, nor a button between icons. In the focus toolbar, icon utilities stay left, transport stays centered, and text buttons (including 倍速) stay right while the center remains the window center.
- **Every practice-toolbar control is boxed.** Use `secondaryButton` or `boxedIconAction` so every clickable control has a hairline outline; primary actions may be filled. Keep one height within a row (`heightLarge` for action rows), e.g. 加入复习 must match 查看原句.
- **One method menu in the control row.** 聆听方式 (带字幕听 / 关键词盲听 / 完全盲听) and 听写方式 (整句听写 / 听音填空 / 听音选词) are one menu button (`practiceMethodMenu`) showing the chosen method, not a segmented control above the prompt. On the playback page it sits at the end of the left group of the controls row above the prompt; on the focus page it sits in the bottom toolbar before 倍速, a `secondaryButton` of `heightLarge` like it. Per-sentence controls (循环本句, 查看原句) stay in the bottom control row, never beside the menu.
- **Study page entry.** Opening the study page from the player bar (and leaving it) swaps the main area's box (`pageSwapKey`) so it fades and lifts in with `practiceSwap`, while the bar slides out and back (`playerBarSwap`).
- **Two button looks.** A standalone button is either filled (`primaryButton`, the one main call to action of a task) or outlined (`secondaryButton`, everything else, cancel and skip included). Borderless text buttons exist only as `groupedButton`, inside a container that outlines the group (option pills, the focus method switch). Do not add a third look.
- **Icons are one family (`icons.go`).** Draw a new icon by the rules at the top of that file: 24×24 grid with the drawing inside 3…21, stroke 1.75 with round caps and joins, `currentColor` only (a fixed colour panics at start-up), line by default, solid only for the transport glyphs (play, pause, previous, next, stop), small dots and an "on" state, containers at rx 2.5, and a line broken around a knob instead of a fill over it. Name an icon for what it means and use it for one meaning only: `repeat` loops a sentence, `refresh` checks for updates, `replay` hears a sentence again, `history` is the play history, `eye` reveals the original, `captions` is the subtitle view, `split` corrects a sentence break, `import` brings files in and `download` fetches. Add a missing meaning as a new icon rather than reusing a neighbour, and look at the whole set with `TestIconSheet` (set `EARLOOP_FOCUS_VIDEO_SCREENSHOT_DIR`).
- **Animate switches.** Wrap swappable practice content in a keyed box using `practiceSwap` (fade plus a 6 DIP lift, 160 ms), and transition segment colors with `practiceColors`. Do not hard show/hide. Respect reduced motion; advance the tester clock past the transition before asserting settled geometry or screenshots.
- **Normal and focus are one switch.** The segmented 普通 / 专注 control (`scopeSwitch`) is the only way in or out of focus practice (专注练习). It sits at the right end of the page bar on both pages at the same position, replaces any "enter focus" button, and the page change animates with `practiceSwap` (the first page the app opens does not fade in). Keep the page bars the same height so the switch does not move.
- **Top band, Cursor style.** The main window has a hidden title bar (`windowOptions`): the sidebar runs to the top edge and the macOS window controls sit over its top-left corner on one `topBarHeight` band that also holds the sidebar fold and import icons; the study page and the focus practice (专注练习) put their header below `mainTopBand`, identical on both, so the 普通 / 专注 switch stays at one position when the scope changes; only the sidebar actions share the window controls' centre line. Never draw a button under the controls (`c.TitleBar()`), keep headers clear with `titleInsets`, and make empty bands `DragWindow`. Test with `tt.SetTitleBar`.
- **No explanatory text.** Pages, cards, dialogs and settings state what a thing is and its current status, never how a feature works; an empty state is one short sentence.
- **Settings are card rows (Magpie style).** Each settings section is a small muted heading over one bordered card (`settingsSection`); its items are rows separated by hairlines (`settingsItem`, via `settingRow`, `settingBlock`, `settingCheck`, `settingsNote`). Only the name (plus a short current status such as 未安装，约 55 MB) sits at the left, the control at the right; settings carry no explanatory descriptions: a `ui.Switch` for an immediate on/off (`settingCheck`), a `segmented` control or a button. Only a control that needs the full width (a grid, a text field, a long segmented list) goes under its label with `settingBlock`.
- **Subtitle correction lives in the subtitle panel.** The labelled "语音纠正断句" control opens whole-episode correction, which listens to the audio locally with Whisper word timestamps and both merges and splits subtitle blocks at real pauses and sentence-final punctuation; there is no AI-model segmentation. Focus practice must not offer a subtitle-correction entry. A per-row "修正这句的断句" action opens the manual dialog, which merges with the previous sentence or splits after a chosen word (times estimated by character share). Both paths write a new transcript version and migrate the session, drafts, bookmarks, learning record and reviews, with an in-session undo.
 Use one instruction line per mode: `note(c, …).FontSize(fontTitle)`. Do not mix a bold `fontHeading` line with smaller muted lines.
- **Keep breathing room.** Separate the switch, instruction, prompt/editor, feedback and action row with the theme's `space3` via `Gap(space3)` on the wrapping boxes; the editor must not touch the buttons.
- Verify every practice UI change on both the playback page and the focus page at 1340×900 and 1120×760.

## 文档与官网文案

文档和官网使用客观、书面化的产品说明。标题直接说明功能，正文明确操作对象、操作方式和结果；避免过于口语化、拟人化、含糊或仅用于营造氛围的描述。引用应用控件时保留实际控件名称。

## Local conventions and verification

- Resolve the framework with `go list -m -f '{{.Dir}}' github.com/egoist/mygo`; read its `ui/doc.go`, `docs/ui/README.md` and the pages for components being changed.
- Keep the existing neutral theme and shared tokens in `internal/desktop/theme.go` and shared button helpers. Do not introduce an extra accent color for a feature. Palettes are `skin`s in `skin.go`: the default is 青冥 (`themeDefault`, used while the preference is empty), the grayscale (`classic`), the palettes of `palettes.go` (each is two seed colours; light and dark skins are derived and tested for 4.5:1 text contrast), and the rainbow prize. Settings → 外观 offers 跟随系统 / 浅色 / 深色 (default follows the system through `c.Theme().Dark`) and the palette picker. Add a colour theme by adding a seed line, never literal colours in views; colours that must differ by appearance are set in `setSkin`.
- UI coordination and screens live in `internal/desktop`; deterministic transcript and practice-range logic lives in `internal/study`.
- Preserve player identity, subtitle IDs, drafts and learning records across view changes. Keep full browsing separate from the opt-in focus page.
- Give each UI interaction change a targeted `ui.NewTester` regression, including disappearance/return and focus or typing when relevant. Inspect rendered default and minimum-size layouts (1340×900 and 1120×760).
- After the last code edit, run the affected tests and direct callers' tests, not unrelated whole-repository suites. Use `go tool mygo vet ./internal/desktop` for native view changes; use scoped race or CGO-disabled checks when relevant.
- Headless rendering does not verify GPU presentation, native dialogs, microphones or real listening quality; state those limits accurately.

Refresh official bundled skills with `go tool mygo install-skills`. Community skill versions are recorded in `skills-lock.json`; inspect updates before applying their instructions.
