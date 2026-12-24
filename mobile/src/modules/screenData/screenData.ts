export interface ScreenState<T> {
	data: T | null;
	/** When the data arrived. */
	loadedAt: number | null;
	error: string | null;
}

/**
 * What a screen shows, while its answers may arrive late, out of order or not at all. A
 * failed load keeps what was there.
 */
export class ScreenData<T> {
	state: ScreenState<T> = { data: null, loadedAt: null, error: null };
	private asked = 0;
	private outdated = 0;

	constructor(private readonly redraw: () => void) {}

	async ask(load: () => Promise<T>) {
		const question = ++this.asked;
		let next: ScreenState<T>;
		try {
			next = { data: await load(), loadedAt: Date.now(), error: null };
		} catch (caught) {
			next = { ...this.state, error: caught instanceof Error ? caught.message : 'The server did not answer.' };
		}
		if (question <= this.outdated) return;
		this.outdated = question;
		this.show(next);
	}

	/** For something this screen just saved. An answer that was already on its way does not know about it. */
	change(update: (data: T) => T) {
		if (this.state.data === null) return;
		this.outdated = this.asked;
		this.show({ ...this.state, data: update(this.state.data) });
	}

	clearError() {
		this.show({ ...this.state, error: null });
	}

	private show(next: ScreenState<T>) {
		this.state = next;
		this.redraw();
	}
}
