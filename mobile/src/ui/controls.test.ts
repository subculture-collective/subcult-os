import { globSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

const root = fileURLToPath(new URL('../..', import.meta.url).href);

type Control = { place: string; tag: string; inside: string };

/** Every `<Pressable …>` of the app, with its attributes and what it holds. */
function controls(): Control[] {
	const files = globSync(['app/**/*.tsx', 'src/**/*.tsx'], { cwd: root });
	return files.flatMap((file) => {
		const source = readFileSync(join(root, file), 'utf8');
		return [...source.matchAll(/<Pressable\b/g)].map(({ index }) => {
			let end = index;
			for (let depth = 0; !(source[end] === '>' && depth === 0); end += 1) {
				if (source[end] === '{') depth += 1;
				if (source[end] === '}') depth -= 1;
			}
			return {
				place: `${file}:${source.slice(0, index).split('\n').length}`,
				tag: source.slice(index, end),
				inside: source.slice(end + 1, source.indexOf('</Pressable>', end)),
			};
		});
	});
}

const places = (found: Control[]) => found.map(({ place }) => place);

describe('controls that a screen reader can use', () => {
	it('finds the controls', () => {
		expect(controls().length).toBeGreaterThan(30);
	});

	it('says what kind of control each one is', () => {
		expect(places(controls().filter(({ tag }) => !/\b(?:accessibilityRole|role)="/.test(tag)))).toEqual([]);
	});

	it('names the ones that only show an icon', () => {
		expect(places(controls().filter(({ tag, inside }) => !tag.includes('accessibilityLabel=') && !/<Text\b|\{content\}/.test(inside)))).toEqual([]);
	});

	it('says which choice is made', () => {
		const states: Record<string, string> = { radio: 'aria-checked=', switch: 'aria-checked=', checkbox: 'aria-checked=', tab: 'aria-selected=' };
		expect(places(controls().filter(({ tag }) => {
			const state = states[/\b(?:accessibilityRole|role)="(\w+)"/.exec(tag)?.[1] ?? ''];
			return state && !tag.includes(state);
		}))).toEqual([]);
	});
});
