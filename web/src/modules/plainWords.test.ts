import { expect, it } from 'vitest';
import { plainWords } from './plainWords';

it('turns the codes of the API into words', () => {
  expect(plainWords('under_review')).toBe('Under review');
  expect(plainWords('role_application.accepted')).toBe('Role application accepted');
  expect(plainWords('queued')).toBe('Queued');
});
