import { describe, expect, it, vi } from 'vitest';

import { ScreenData } from './screenData';

function question<T>() {
	let answer!: (data: T) => void;
	let fail!: (error: Error) => void;
	const load = () => new Promise<T>((resolve, reject) => {
		answer = resolve;
		fail = reject;
	});
	return { load, answer: (data: T) => answer(data), fail: (message: string) => fail(new Error(message)) };
}

describe('ScreenData', () => {
	it('keeps what was there when a load fails, and drops the message after the next good one', async () => {
		const redraw = vi.fn();
		const screen = new ScreenData<number>(redraw);
		await screen.ask(async () => 41);
		const { loadedAt } = screen.state;
		await screen.ask(async () => { throw new Error('no connection'); });
		expect(screen.state).toEqual({ data: 41, loadedAt, error: 'no connection' });
		await screen.ask(async () => 42);
		expect(screen.state).toMatchObject({ data: 42, error: null });
		expect(redraw).toHaveBeenCalledTimes(3);
	});

	it('ignores an answer that is older than the one on the screen', async () => {
		const screen = new ScreenData<string>(() => undefined);
		const first = question<string>();
		const second = question<string>();
		const asked = [screen.ask(first.load), screen.ask(second.load)];
		second.answer('new');
		await asked[1];
		first.answer('old');
		await asked[0];
		expect(screen.state.data).toBe('new');
	});

	it('shows slow answers even when the next question was already asked', async () => {
		const screen = new ScreenData<string>(() => undefined);
		const slow = question<string>();
		const asked = screen.ask(slow.load);
		void screen.ask(question<string>().load);
		slow.answer('slow');
		await asked;
		expect(screen.state.data).toBe('slow');
	});

	it('does not let an answer from before a save undo it', async () => {
		const screen = new ScreenData<string[]>(() => undefined);
		await screen.ask(async () => ['doors']);
		const late = question<string[]>();
		const asked = screen.ask(late.load);
		screen.change((items) => [...items, 'cleanup']);
		late.answer(['doors']);
		await asked;
		expect(screen.state.data).toEqual(['doors', 'cleanup']);
		await screen.ask(async () => ['doors', 'cleanup', 'bar']);
		expect(screen.state.data).toHaveLength(3);
	});

	it('has nothing to change before the first answer', () => {
		const screen = new ScreenData<string[]>(() => undefined);
		screen.change((items) => [...items, 'cleanup']);
		expect(screen.state.data).toBeNull();
	});
});
