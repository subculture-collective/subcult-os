import { memo, useMemo } from 'react';
import { timeZones } from '../modules/showTime/showTime';

/** Chooses the zone of the place where a show happens. `optional` offers to leave it out. */
export const TimeZoneField = memo(function TimeZoneField({ value, optional = false, disabled, onChange }: { value: string; optional?: boolean; disabled: boolean; onChange: (timeZone: string) => void }) {
  const zones = useMemo(() => [...new Set([...(value ? [value] : []), ...timeZones()])].sort(), [value]);
  return (
    <label className="block space-y-2 text-sm">
      <span className="text-fg-secondary">Time zone</span>
      <select className="field py-3" value={value} required={!optional} disabled={disabled} onChange={(changed) => onChange(changed.target.value)}>
        {optional || !value ? <option value="">{optional ? 'Not set' : 'Choose a time zone'}</option> : null}
        {zones.map((zone) => <option key={zone} value={zone}>{zone.replaceAll('_', ' ')}</option>)}
      </select>
    </label>
  );
});
