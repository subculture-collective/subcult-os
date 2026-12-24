/** Offers to move the open shifts along with the start of a show that is not announced yet. */
export function MoveShiftsField({ checked, disabled, onChange }: { checked: boolean; disabled: boolean; onChange: (checked: boolean) => void }) {
  return (
    <label className="flex items-start gap-3 text-sm leading-6 text-fg-secondary">
      <input className="mt-1" type="checkbox" checked={checked} disabled={disabled} onChange={(changed) => onChange(changed.target.checked)} />
      <span>Move open shifts and tasks by the same amount of time. The people on them get an email about the new time.</span>
    </label>
  );
}
