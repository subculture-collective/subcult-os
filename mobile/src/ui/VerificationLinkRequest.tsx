import { useThemedStyles } from '@/theme/ThemeProvider';
import type { Tokens } from '@/theme/tokens';
import { useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';

import * as authAPI from '@/api/auth';
import { verificationRequestNotice } from '@/modules/auth/recoveryModel';
import { Field } from '@/ui/Field';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { SpokenText } from '@/ui/SpokenText';

// Asks for a new verification email. Without a known address, the person types it.
export function VerificationLinkRequest({ email: knownEmail }: { email?: string }) {

  const styles = useThemedStyles(createStyles);

  const [typedEmail, setTypedEmail] = useState('');
  const [working, setWorking] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  async function requestLink() {
    const email = (knownEmail ?? typedEmail).trim();
    setError(null);
    setNotice(null);
    if (!email.includes('@')) {
      setError('Enter a valid email address.');
      return;
    }
    setWorking(true);
    try {
      await authAPI.requestVerification(email);
      setNotice(verificationRequestNotice(email));
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to ask for a new link');
    } finally {
      setWorking(false);
    }
  }

  return (
    <View style={styles.request}>
      {knownEmail === undefined ? (
        <Field
          value={typedEmail}
          onChangeText={setTypedEmail}
          autoCapitalize="none"
          autoCorrect={false}
          keyboardType="email-address"
          autoComplete="email"
          textContentType="emailAddress"
          placeholder="Email address"
        />
      ) : null}
      <PrimaryButton variant="secondary" busy={working} onPress={requestLink} label={working ? 'Working…' : 'Send me a new link'} />
      {error ? <SpokenText style={styles.error}>{error}</SpokenText> : null}
      {notice ? <SpokenText style={styles.notice}>{notice}</SpokenText> : null}
    </View>
  );
}

const createStyles = (tokens: Tokens) => StyleSheet.create({
  request: { gap: 12 },
  error: { color: tokens.color.status.danger, fontWeight: '700', lineHeight: 20 },
  notice: { color: tokens.color.status.success, fontWeight: '700', lineHeight: 20 },
});
