import { SIGN_IN_FIRST } from '../api';

type ActionNoticeProps = { error: string | null; message: string | null; onDismiss: () => void };

/**
 * What the last action on a page did. It stays in view while the page scrolls, because the
 * button that was pressed can be far below it.
 */
export function ActionNotice({ error: refusal, message, onDismiss }: ActionNoticeProps) {
  // The sign-in bar at the top of the page says it, with a link.
  const error = refusal === SIGN_IN_FIRST ? null : refusal;
  const shown = error || message;
  const tone = error ? 'notice-danger' : 'notice-success';
  return (
    <div className={shown ? `action-notice ${tone} sticky top-3 z-10 flex items-center justify-between gap-4 rounded-control border px-4 py-3 text-sm leading-6` : 'sr-only'}>
      <div className="min-w-0 [overflow-wrap:anywhere]">
        {error ? <p role="alert">{error}</p> : null}
        {/* Always on the page, so that a screen reader notices when its text changes. */}
        <p role="status" aria-atomic="true">{message}</p>
      </div>
      {shown ? <button type="button" className="shrink-0 underline underline-offset-4" onClick={onDismiss}>Dismiss</button> : null}
    </div>
  );
}
