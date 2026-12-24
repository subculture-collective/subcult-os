import { useEffect } from 'react';
import { AccessibilityInfo, Platform, Text, type StyleProp, type TextStyle } from 'react-native';

/** Has VoiceOver say a text when it appears or changes. Android and the web do that from the live region or the alert role, so there it would be said twice. */
export function useSpoken(text: string | null) {
	useEffect(() => {
		if (text && Platform.OS === 'ios') AccessibilityInfo.announceForAccessibilityWithOptions(text, { queue: true });
	}, [text]);
}

/** What went wrong, or what was done. A screen reader says it when it appears, wherever its reader is on the screen. */
export function SpokenText({ children, style }: { children: string; style?: StyleProp<TextStyle> }) {
	useSpoken(children);

	return <Text accessibilityRole="alert" accessibilityLiveRegion="polite" style={style}>{children}</Text>;
}
