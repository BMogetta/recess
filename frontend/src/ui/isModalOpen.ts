// ModalOverlay marks its root; older dialogs (useFocusTrap, game round
// summaries) only carry the ARIA modal roles.
const MODAL_SELECTOR =
  '[data-modal-overlay], [role="dialog"][aria-modal="true"], [role="alertdialog"]'

/**
 * Whether a modal dialog is open anywhere on the page. Page-wide key
 * handlers check it so a key meant for the dialog (Escape, a shortcut) does
 * not also act on the game underneath.
 */
export function isModalOpen(): boolean {
  return document.querySelector(MODAL_SELECTOR) !== null
}
