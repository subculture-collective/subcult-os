import type { ReactNode } from 'react';
import { StyleSheet, Text, View } from 'react-native';

import { useThemedStyles } from '@/theme/ThemeProvider';
import type { Tokens } from '@/theme/tokens';
import { PrimaryButton } from '@/ui/PrimaryButton';

/** Asks before something that nobody can take back. Not an Alert: the web build has none. */
export function ConfirmAction({ question, action, keep, danger = false, busy, onConfirm, onKeep }: { question: ReactNode; action: string; keep: string; danger?: boolean; busy: boolean; onConfirm: () => void; onKeep: () => void }) {
	const styles = useThemedStyles(createStyles);

	return (
		<View style={styles.box} accessibilityLiveRegion="polite">
			<Text style={styles.question}>{question}</Text>
			<View style={styles.buttons}>
				<PrimaryButton variant={danger ? 'danger' : 'primary'} busy={busy} onPress={onConfirm} label={action} />
				<PrimaryButton variant="secondary" disabled={busy} onPress={onKeep} label={keep} />
			</View>
		</View>
	);
}

const createStyles = (tokens: Tokens) => StyleSheet.create({
	box: { gap: 12, marginTop: 12, borderTopWidth: 1, borderTopColor: tokens.color.border.subtle, paddingTop: 12 },
	question: { color: tokens.color.text.primary, fontWeight: '600', lineHeight: 21 },
	buttons: { flexDirection: 'row', flexWrap: 'wrap', gap: 10 },
});
