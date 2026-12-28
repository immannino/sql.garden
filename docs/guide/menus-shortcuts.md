# Menus and shortcuts

sql.garden provides standard desktop menus: **File**, **Edit**, **Insert**, **View**, **Window**, and **Help**. On macOS they appear in the system menu bar. On Windows and Linux they sit at the top-left of the window without a **Window** menu, and **Settings…** is at the bottom of **File**. The web sandbox renders the same in-window menus minus desktop-only items (workspace folders, templates, windows, and settings).

Shortcuts below use macOS notation. On Windows and Linux, substitute **Ctrl** for **⌘**, **Alt** for **⌥**, and **Shift** for **⇧**. In the web sandbox, the browser reserves some shortcuts (such as **⌘T** for a new tab); use the menu for those actions.

Press **?** on the canvas, or select **Help → Keyboard Shortcuts**, to view this reference inside the app.

## Single-key shortcuts

When no editor or input field is focused, single keys trigger common canvas actions: **Q** adds a query, **C** a chart, **N** a note, **S** a section, **T** a test, **G** an ingest node, and **E** an exercise. **F** fits all nodes in view, **L** toggles the Layers panel, **/** toggles the Query panel, and **I** opens Import.

## Toolbars

- **Top toolbar:** **Canvas / Document** view switch, **Run All** (or **Run all in order** in [Document view](/guide/document-view)), **Import**, **Export** (HTML report), and **Fit View**. Selecting two or more nodes on the canvas reveals alignment and distribution controls.
- **Bottom toolbar:** Quick-add buttons for **SQL** (query), **Chart**, **Ingest**, **MD** (note), and **Section**, plus **+** for **Test** and **Exercise**.
- **Left rail:** Toggles the **Layers**, **Exercises**, **Tests**, and **Query** panels, and opens **Settings**.
- **Context menu:** Right-click the canvas or a node for contextual actions such as **Duplicate**, **Wrap in Section**, and **Arrange as Mosaic**.

## Every menu item

<MenuReference />

<script setup>
import MenuReference from '../.vitepress/theme/MenuReference.vue'
</script>
