import { useFocusEffect } from 'expo-router';
import { useCallback, useReducer, useRef } from 'react';
import { AppState } from 'react-native';

import { ScreenData } from '@/modules/screenData/screenData';

/**
 * Runs when the screen comes to the front: when it opens, when somebody goes back to it and
 * when they return to the app. With `every`, also each time that many milliseconds pass.
 */
export function useAtFront(run: () => void, every?: number, key = '') {
	const newest = useRef(run);
	newest.current = run;
	useFocusEffect(useCallback(() => {
		newest.current();
		const app = AppState.addEventListener('change', (state) => {
			if (state === 'active') newest.current();
		});
		const timer = every ? setInterval(() => {
			if (AppState.currentState === 'active') newest.current();
		}, every) : undefined;
		return () => {
			app.remove();
			clearInterval(timer);
		};
	}, [every, key]));
}

/** Loads what a screen shows, and again when it comes to the front. An empty key loads nothing. */
export function useScreenData<T>(key: string, load: () => Promise<T>, every?: number) {
	const [, redraw] = useReducer((count: number) => count + 1, 0);
	const current = useRef<{ key: string; screen: ScreenData<T> } | null>(null);
	if (current.current?.key !== key) current.current = { key, screen: new ScreenData<T>(redraw) };
	const { screen } = current.current;

	useAtFront(() => {
		if (key) void screen.ask(load);
	}, every, key);

	return {
		...screen.state,
		loading: key !== '' && screen.state.data === null && screen.state.error === null,
		change: (update: (data: T) => T) => screen.change(update),
		reload: () => {
			screen.clearError();
			void screen.ask(load);
		},
	};
}
