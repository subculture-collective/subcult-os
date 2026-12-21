import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { MoneyField } from './MoneyField';

const render = (value: string, error: string | null) =>
  renderToStaticMarkup(<MoneyField label="Amount" value={value} onChange={() => {}} error={error} />);

describe('MoneyField', () => {
  it('shows the error beside text that is not an amount', () => {
    const html = render('abc', 'Enter an amount.');
    expect(html).toContain('value="abc"');
    expect(html).toContain('aria-invalid="true"');
    expect(html).toContain('role="alert"');
  });

  it('shows no error for a readable or untouched field', () => {
    expect(render('12.50', null)).not.toContain('role="alert"');
    expect(render('', 'Enter an amount.')).not.toContain('role="alert"');
  });
});
