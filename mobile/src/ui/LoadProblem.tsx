import { StyleSheet, Text, View } from 'react-native';

import { formatShowClock } from '@/modules/showTime/showTime';
import { useThemedStyles } from '@/theme/ThemeProvider';
import type { Tokens } from '@/theme/tokens';
import { PrimaryButton } from '@/ui/PrimaryButton';

/** Says that a load failed and how old the things on the screen are, and offers another try. */
export function LoadProblem({ error, loadedAt, onRetry }: { error: string | null; loadedAt: number | null; onRetry: () => void }) {
	const styles = useThemedStyles(createStyles);

	if (!error) return null;
	return (
		<View style={styles.box} accessibilityRole="alert">
			<Text style={styles.error}>{error}</Text>
			{loadedAt ? <Text style={styles.age}>This is what was here at {formatShowClock(new Date(loadedAt).toISOString(), null)}.</Text> : null}
			<PrimaryButton variant="secondary" onPress={onRetry} label="Try again" style={styles.button} />
		</View>
	);
}

const createStyles = (tokens: Tokens) => StyleSheet.create({
	box: { gap: 8 },
	error: { color: tokens.color.status.danger, fontWeight: '700', lineHeight: 20 },
	age: { color: tokens.color.text.muted, fontWeight: '600', lineHeight: 20 },
	button: { alignSelf: 'flex-start' },
});
