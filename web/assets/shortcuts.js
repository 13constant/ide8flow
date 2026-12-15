export function shortcutsDialog(showDialog) {
  showDialog("shortcuts", "Keyboard shortcuts", `<div class="shortcuts-list">
    <div>Search screens and layers <kbd>Ctrl / ⌘ + K</kbd></div>
    <div>Save project <kbd>Ctrl / ⌘ + S</kbd></div>
    <div>Preview project <kbd>Ctrl / ⌘ + Enter</kbd></div>
    <div>Export frontend <kbd>Ctrl / ⌘ + Shift + E</kbd></div>
    <div>Open settings <kbd>Ctrl / ⌘ + ,</kbd></div>
    <div>Resize focused sidebar edge <kbd>← / →</kbd></div>
    <div>Reset focused sidebar width <kbd>Enter</kbd></div>
    <div>Focus the brief <kbd>/</kbd></div>
    <div>Generate from the brief <kbd>Enter</kbd></div>
    <div>New line in brief <kbd>Shift + Enter</kbd></div>
    <div>Select tool <kbd>V</kbd></div><div>Pan tool <kbd>H</kbd></div>
    <div>Fit canvas <kbd>0</kbd></div><div>Zoom in and out <kbd>+ / −</kbd></div>
    <div>Move focused screen <kbd>Alt + arrow</kbd></div>
    <div>Preview a screen <kbd>Double-click / Enter</kbd></div>
    <div>Pan from anywhere <kbd>Space + drag</kbd></div>
    <div>Zoom at cursor <kbd>Ctrl / ⌘ + wheel</kbd></div>
    <div>Undo <kbd>Ctrl / ⌘ + Z</kbd></div><div>Redo <kbd>Ctrl / ⌘ + Shift + Z</kbd></div>
  </div>`);
}


export function projectShortcut(event, save) {
  if (!(event.ctrlKey || event.metaKey) || event.altKey) return false;
  const key = event.key.toLowerCase();
  if (key === "s" && !event.shiftKey) {
    event.preventDefault();
    save();
    return true;
  }
  const action = key === "enter" ? "preview" : key === "e" && event.shiftKey ? "export" : key === "," ? "settings" : "";
  if (!action) return false;
  event.preventDefault();
  document.querySelector('[data-action="' + action + '"]:enabled')?.click();
  return true;
}
