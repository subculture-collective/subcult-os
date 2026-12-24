import { useThemedStyles } from '@/theme/ThemeProvider';
import type { Tokens } from '@/theme/tokens';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { ScrollView, StyleSheet, Text, View } from 'react-native';

import { useAuth } from '@/auth/AuthContext';
import { newPasswordProblem } from '@/modules/auth/recoveryModel';
import { Field } from '@/ui/Field';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { SpokenText } from '@/ui/SpokenText';
import { VerificationLinkRequest } from '@/ui/VerificationLinkRequest';

// Opened from the email that sign-up sends. The name and the password are asked for here,
// because only the person who reads that address gets this far.
export default function VerifyEmailScreen() {

  const styles = useThemedStyles(createStyles);

  const params = useLocalSearchParams<{ token?: string }>();
  const token = typeof params.token === 'string' ? params.token : '';
  const { verifyEmail } = useAuth();
  const [displayName, setDisplayName] = useState('');
  const [password, setPassword] = useState('');
  const [confirmation, setConfirmation] = useState('');
  const [working, setWorking] = useState(false);
  const [error, setError] = useState<string | null>(token ? null : 'This verification link is missing its token.');

  async function submit() {
    const problem = newPasswordProblem(password, confirmation);
    setError(problem);
    if (problem) return;
    setWorking(true);
    try {
      await verifyEmail(token, password, displayName.trim() || undefined);
      router.replace('/staff');
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to verify email');
    } finally {
      setWorking(false);
    }
  }

  return (
    <ScrollView style={styles.screen} contentContainerStyle={styles.content} keyboardShouldPersistTaps="handled">
      <Text style={styles.kicker}>Account verification</Text>
      <Text style={styles.title}>Finish your account</Text>
      {token ? (
        <>
          <Text style={styles.body}>Choose a password. You are then signed in.</Text>
          <Field value={displayName} onChangeText={setDisplayName} autoComplete="name" textContentType="name" placeholder="Your name (optional)" />
          <Field value={password} onChangeText={setPassword} secureTextEntry autoComplete="new-password" textContentType="newPassword" placeholder="Password" />
          <Field value={confirmation} onChangeText={setConfirmation} secureTextEntry autoComplete="new-password" textContentType="newPassword" placeholder="Confirm password" />
        </>
      ) : null}
      {error ? <SpokenText style={styles.error}>{error}</SpokenText> : null}
      {token ? <PrimaryButton busy={working} onPress={submit} style={styles.button} label={working ? 'Working…' : 'Verify email and sign in'} /> : null}
      <View style={styles.other}>
        <Text style={styles.body}>If you already verified this email, sign in. If the link has expired, ask for a new one.</Text>
        <VerificationLinkRequest />
        <PrimaryButton onPress={() => router.replace('/login')} style={styles.button} label="Return to sign in" />
      </View>
    </ScrollView>
  );
}

const createStyles = (tokens: Tokens) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: tokens.color.surface.panel },
  content: { flexGrow: 1, justifyContent: 'center', padding: 24, gap: 14 },
  kicker: { color: tokens.color.text.muted, textTransform: 'uppercase', letterSpacing: 1.5, fontSize: tokens.type['label'], fontWeight: '700' },
  title: { color: tokens.color.text.primary, fontSize: 34, fontWeight: '700', letterSpacing: -1 },
  body: { color: tokens.color.text.secondary, fontSize: 16, lineHeight: 23 },
  error: { color: tokens.color.status.danger, fontWeight: '700', lineHeight: 20 },
  other: { marginTop: 16, gap: 14 },
  button: { alignSelf: 'flex-start' },
});
