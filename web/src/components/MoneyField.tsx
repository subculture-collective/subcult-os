type MoneyFieldProps = {
  label: string;
  value: string;
  onChange: (value: string) => void;
  /** Shown once the field has text, so an untouched form is not an error. */
  error: string | null;
  hint?: string;
  placeholder?: string;
  disabled?: boolean;
  className?: string;
};

// A number input reports unreadable text as an empty string. A text input keeps
// what was typed, so the error can sit beside it.
export function MoneyField({ label, value, onChange, error, hint, placeholder, disabled, className = '' }: MoneyFieldProps) {
  const shownError = value.trim() ? error : null;

  return (
    <label className={`block space-y-2 text-sm ${className}`}>
      <span className="text-fg-secondary">{label}</span>
      <input
        className="field py-3"
        type="text"
        inputMode="decimal"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={placeholder}
        aria-invalid={shownError ? true : undefined}
        required
        disabled={disabled}
      />
      {shownError ? <p role="alert" className="text-xs leading-5 text-status-danger">{shownError}</p> : null}
      {hint ? <p className="text-xs leading-5 text-fg-muted">{hint}</p> : null}
    </label>
  );
}
