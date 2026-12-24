import { useThemedStyles } from '@/theme/ThemeProvider';
import type { Tokens } from '@/theme/tokens';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';

import { useAuth } from '@/auth/AuthContext';
import { unverifiedEmailError } from '@/modules/auth/recoveryModel';
import { Field } from '@/ui/Field';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { SpokenText } from '@/ui/SpokenText';
import { VerificationLinkRequest } from '@/ui/VerificationLinkRequest';

type Mode = 'login' | 'signup';

export default function LoginScreen() {

  const styles = useThemedStyles(createStyles);

  const params = useLocalSearchParams<{ next?: string; mode?: Mode; notice?: string }>();
  const next = typeof params.next === 'string' && params.next.startsWith('/') ? params.next : '/staff';
  const [mode, setMode] = useState<Mode>(params.mode === 'signup' ? 'signup' : 'login');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(
    params.notice === 'recovered' ? 'Password updated. Every session was signed out; sign in with the new password.' : null,
  );
  const [unverifiedEmail, setUnverifiedEmail] = useState<string | null>(null);
  const { signIn, signUp, loading } = useAuth();

  async function submit() {
    const trimmedEmail = email.trim();
    setError(null);
    setNotice(null);
    setUnverifiedEmail(null);

    if (!trimmedEmail || !trimmedEmail.includes('@')) {
      setError('Enter a valid email address.');
      return;
    }
    if (mode === 'login' && password.length < 8) {
      setError('Password must be at least 8 characters.');
      return;
    }

    try {
      if (mode === 'signup') {
        const result = await signUp(trimmedEmail);
        setNotice(`Check ${result.email} for a link. The page it opens asks for your name and a password.`);
        setUnverifiedEmail(result.email);
        return;
      } else {
        await signIn(trimmedEmail, password);
      }
      router.replace(next as never);
    } catch (caught) {
      if (caught instanceof Error && caught.message === unverifiedEmailError) {
        setUnverifiedEmail(trimmedEmail);
        setError('Verify your email before signing in. Use the link we sent you, or ask for a new one.');
        return;
      }
      setError(caught instanceof Error ? caught.message : 'Unable to continue');
    }
  }

  return (
    <ScrollView style={styles.screen} contentContainerStyle={styles.content} keyboardShouldPersistTaps="handled">
      <Text style={styles.kicker}>Operator access</Text>
      <Text style={styles.title}>{mode === 'signup' ? 'Create account' : 'Sign in'}</Text>
      <Text style={styles.body}>Staff mode, door search and check-in need a workspace account.</Text>

      <View accessibilityRole="tablist" style={styles.tabs}>
        <Pressable accessibilityRole="tab" aria-selected={mode === 'login'} onPress={() => setMode('login')} style={[styles.tab, mode === 'login' && styles.tabActive]}>
          <Text style={[styles.tabText, mode === 'login' && styles.tabTextActive]}>Sign in</Text>
        </Pressable>
        <Pressable accessibilityRole="tab" aria-selected={mode === 'signup'} onPress={() => setMode('signup')} style={[styles.tab, mode === 'signup' && styles.tabActive]}>
          <Text style={[styles.tabText, mode === 'signup' && styles.tabTextActive]}>Create</Text>
        </Pressable>
      </View>

      <View style={styles.card}>
        <Field
          value={email}
          onChangeText={setEmail}
          autoCapitalize="none"
          autoCorrect={false}
          keyboardType="email-address"
          placeholder="Email address"
        />
        {mode === 'login' ? (
          <Field
            value={password}
            onChangeText={setPassword}
            secureTextEntry
            placeholder="Password"
          />
        ) : null}
        {error ? <SpokenText style={styles.error}>{error}</SpokenText> : null}
        {notice ? <SpokenText style={styles.notice}>{notice}</SpokenText> : null}
        <PrimaryButton busy={loading} onPress={submit} style={styles.button} label={loading ? 'Working…' : mode === 'signup' ? 'Create account' : 'Sign in'} />
        {unverifiedEmail ? <VerificationLinkRequest key={unverifiedEmail} email={unverifiedEmail} /> : null}
        {mode === 'login' ? (
          <Pressable accessibilityRole="link" onPress={() => router.push('/recover-password')}>
            <Text style={styles.link}>Forgot password?</Text>
          </Pressable>
        ) : null}
      </View>
    </ScrollView>
  );
}

const createStyles = (tokens: Tokens) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: tokens.color.surface.panel },
  content: { flexGrow: 1, justifyContent: 'center', padding: 24, gap: 14 },
  kicker: { alignSelf: 'flex-start', color: tokens.color.text.muted, backgroundColor: tokens.color.surface.inset, paddingHorizontal: 8, paddingVertical: 4, borderRadius: tokens.radius.pill, overflow: 'hidden', textTransform: 'uppercase', letterSpacing: 1.5, fontSize: tokens.type['label'], fontWeight: '700' },
  title: { color: tokens.color.text.primary, fontSize: 36, fontWeight: '700', letterSpacing: -1.2 },
  body: { color: tokens.color.text.muted, fontSize: 16, lineHeight: 23, marginBottom: 12 },
  tabs: { flexDirection: 'row', gap: 8, backgroundColor: tokens.color.surface.inset, borderRadius: tokens.radius.pill, padding: 5, alignSelf: 'flex-start' },
  tab: { paddingHorizontal: 16, paddingVertical: 9, borderRadius: tokens.radius.pill },
  tabActive: { backgroundColor: tokens.color.action.primary },
  tabText: { color: tokens.color.text.muted, fontWeight: '700' },
  tabTextActive: { color: tokens.color.text.inverse },
  card: { marginTop: 8, gap: 12, backgroundColor: tokens.color.surface.inset, borderRadius: tokens.radius.panel, padding: 20 },
  error: { color: tokens.color.status.danger, fontWeight: '700', lineHeight: 20 },
  notice: { color: tokens.color.status.success, fontWeight: '700', lineHeight: 20 },
  button: { marginTop: 4 },
  link: { color: tokens.color.text.primary, fontWeight: '700', fontSize: tokens.type['body'], textAlign: 'center' },
});
