# Menus and shortcuts

sql.garden has the menus you'd expect from a desktop app: **File**, **Edit**, **Insert**, **View**, **Window** and **Help**. On macOS they're in the menu bar at the top of the screen. On Windows and Linux they're at the top left of the window: there's no **Window** menu (use the window's own buttons), and **Settings…** is at the end of **File**. The web sandbox shows the menus in the window too, without the items that need the desktop app (workspace folders, windows and settings).

Shortcuts are shown for macOS. On Windows and Linux, use **Ctrl** for **⌘**, **Alt** for **⌥** and **Shift** for **⇧**. In the web sandbox, the browser keeps a few keys for itself, such as **⌘T** for a new browser tab; use the menu instead.

Press **?** on the canvas, or choose **Help → Keyboard Shortcuts**, to see this list in the app.

## Single-key shortcuts

When you aren't typing in a query or a field, single keys act on the canvas: **Q** adds a query, **C** a chart, **N** a note, **S** a section, **T** a test, **G** an ingest node and **E** an exercise. **F** fits every node in view, **L** shows the Layers panel, **/** the Query panel, and **I** opens Import.

## The toolbars

- **Top toolbar:** **Run All**, **Import**, **Export** (an HTML report of the canvas) and **Fit View**. With two or more nodes selected, it also shows buttons to align and distribute them.
- **Bottom toolbar:** adds nodes: **SQL** (a query), **Chart**, **Ingest**, **MD** (a note) and **Section**. **+** has the rest: **Test** and **Exercise**.
- **Left rail:** shows and hides the **Layers**, **Exercises**, **Tests** and **Query** panels, and opens **Settings**.
- **Right-click** the canvas or a node for the actions that apply there, such as **Duplicate**, **Wrap in Section** and **Arrange as Mosaic**.

## Every menu item

<MenuReference />

<script setup>
import MenuReference from '../.vitepress/theme/MenuReference.vue'
</script>
