import { useThemeTokens, useThemedStyles } from '@/theme/ThemeProvider';
import type { Tokens } from '@/theme/tokens';
import { Link, useLocalSearchParams } from 'expo-router';
import { CheckCircle2, ChevronLeft, Search, Ticket, UserCheck } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';

import { checkInTicket, searchDoorTickets } from '@/api/door';
import type { DoorTicketDTO } from '@/api/types';
import { useAuth } from '@/auth/AuthContext';
import { scanFailure, scanResult } from '@/modules/door/scanResult';
import { safeBack } from '@/navigation/safeBack';
import { Field } from '@/ui/Field';
import { Pill } from '@/ui/Pill';
import { LoadProblem } from '@/ui/LoadProblem';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { SpokenText } from '@/ui/SpokenText';
import {
  ticketJourneyDoorBadge,
  doorCheckInButtonLabel,
} from '@/modules/tickets/ticketJourney';

const doorTones = { Ready: 'neutral', 'Checked in': 'success', 'Already checked in': 'warning', 'Not eligible': 'danger' } as const;

export default function DoorScreen() {
  const tokens = useThemeTokens();
  const styles = useThemedStyles(createStyles);

  const params = useLocalSearchParams<{ eventId?: string }>();
  const eventID = typeof params.eventId === 'string' ? params.eventId : '';
  const { user, loading: authLoading, error: accountError, refresh } = useAuth();
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<DoorTicketDTO[]>([]);
  const [loading, setLoading] = useState(false);
  const [checkingIn, setCheckingIn] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  // Whether the notice says that somebody was let in. Only that gets the green check mark.
  const [admitted, setAdmitted] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function search() {
    const trimmed = query.trim();
    setNotice(null);
    setAdmitted(false);
    setError(null);
    if (!trimmed) {
      setNotice('Type an email, name, or exact ticket code.');
      return;
    }
    if (!eventID) {
      setError('Missing event ID. Open Door from Staff mode.');
      return;
    }

    setLoading(true);
    try {
      const loaded = await searchDoorTickets(eventID, trimmed);
      setResults(loaded);
      setNotice(loaded.length === 0 ? `No matches for “${trimmed}”. A full ticket code also finds a ticket that no longer gives entry, and says why.` : `${loaded.length} ticket${loaded.length === 1 ? '' : 's'} found.`);
    } catch (caught) {
      setResults([]);
      setError(caught instanceof Error ? caught.message : 'Unable to search tickets');
    } finally {
      setLoading(false);
    }
  }

  async function checkIn(ticket: DoorTicketDTO) {
    if (!eventID) return;
    setCheckingIn(ticket.code);
    setNotice(null);
    setAdmitted(false);
    setError(null);
    try {
      const updated = await checkInTicket(eventID, ticket.code);
      setResults((current) => current.map((item) => (item.code === updated.code ? updated : item)));
      const result = scanResult(updated);
      setNotice(`${result.title} — ${result.detail}`);
      setAdmitted(result.kind === 'admitted');
    } catch (caught) {
      const failure = scanFailure(caught);
      // The list stays when nothing was checked, so the same button can try again.
      if (failure.kind === 'refused') setResults([]);
      setError(`${failure.title}: ${failure.detail}`);
    } finally {
      setCheckingIn(null);
    }
  }

  if (authLoading) {
    return <CenteredDoorState title="Checking session…" />;
  }

  if (!user) {
    return (
      <View style={styles.authGate}>
        <LoadProblem error={accountError} loadedAt={null} onRetry={() => void refresh()} />
        <Text style={styles.emptyTitle}>Door requires sign in</Text>
        <Text style={styles.emptyBody}>Sign in with a workspace account to search and check in tickets.</Text>
        <Link href={{ pathname: '/login', params: { next: eventID ? `/door?eventId=${eventID}` : '/staff' } }} style={styles.authButton}>Sign in</Link>
      </View>
    );
  }

  return (
    <View style={styles.screen}>
      <View style={styles.header}>
        <Pressable accessibilityRole="button" accessibilityLabel="Back" onPress={() => safeBack('/staff')} style={styles.backButton}>
          <ChevronLeft size={24} color={tokens.color.text.primary} />
        </Pressable>
        <View>
          <Text style={styles.kicker}>Door Mode</Text>
          <Text style={styles.title}>Guest List</Text>
        </View>
      </View>

      <ScrollView contentContainerStyle={styles.content} keyboardShouldPersistTaps="handled">
        <Field
          icon={<Search size={20} color={tokens.color.text.muted} />}
          placeholder="Name, email, or ticket code"
          autoCapitalize="none"
          autoCorrect={false}
          value={query}
          onChangeText={setQuery}
          onSubmitEditing={search}
        />
        <PrimaryButton busy={loading} onPress={search} style={styles.doorButton} icon={<Search size={20} color={tokens.color.text.inverse} />} label={loading ? 'Searching…' : 'Search'} />

        {error ? <SpokenText style={styles.errorText}>{error}</SpokenText> : null}
        {notice ? <View style={styles.notice}>{admitted ? <CheckCircle2 size={20} color={tokens.color.status.success} /> : null}<SpokenText style={styles.noticeText}>{notice}</SpokenText></View> : null}

        {results.map((ticket) => (
          <View key={ticket.id} style={styles.resultCard}>
            <View style={styles.resultHeader}>
              <Pill tone={doorTones[ticketJourneyDoorBadge(ticket)]}>{ticketJourneyDoorBadge(ticket)}</Pill>
              <Ticket size={20} color={tokens.color.text.muted} />
            </View>
            <Text style={styles.guestName}>{ticket.displayName ?? 'Guest'}</Text>
            <Text style={styles.guestMeta}>{ticket.code} · {{ 'Checked in': 'Admitted', 'Already checked in': 'This ticket was used before', Ready: 'Ready for entry', 'Not eligible': 'Do not admit' }[ticketJourneyDoorBadge(ticket)]}</Text>
            {ticket.refusal ? <Text style={styles.errorText}>{ticket.refusal}</Text> : null}
            <View style={styles.divider} />
            <PrimaryButton
              disabled={ticketJourneyDoorBadge(ticket) !== 'Ready'}
              busy={checkingIn === ticket.code}
              onPress={() => void checkIn(ticket)}
              style={styles.doorButton}
              icon={<UserCheck size={20} color={tokens.color.text.inverse} />}
              label={doorCheckInButtonLabel(checkingIn === ticket.code, ticket.status === 'checked_in')}
            />
          </View>
        ))}
      </ScrollView>
    </View>
  );
}

function CenteredDoorState({ title }: { title: string }) {

  const styles = useThemedStyles(createStyles);

  return <View style={styles.authGate}><Text style={styles.emptyTitle}>{title}</Text></View>;
}

const createStyles = (tokens: Tokens) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: tokens.color.surface.panel, padding: 24, paddingTop: 56 },
  authGate: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24, backgroundColor: tokens.color.surface.panel },
  authButton: { marginTop: 8, backgroundColor: tokens.color.action.primary, color: tokens.color.text.inverse, paddingHorizontal: 22, paddingVertical: 14, borderRadius: tokens.radius.control, overflow: 'hidden', fontWeight: '700' },
  emptyTitle: { color: tokens.color.text.primary, fontSize: 24, fontWeight: '700', textAlign: 'center', marginBottom: 8 },
  emptyBody: { color: tokens.color.text.muted, textAlign: 'center', lineHeight: 21, marginBottom: 8 },
  header: { flexDirection: 'row', alignItems: 'center', gap: 16, marginBottom: 24 },
  backButton: { width: 40, height: 40, borderRadius: 20, backgroundColor: tokens.color.surface.inset, alignItems: 'center', justifyContent: 'center' },
  kicker: { alignSelf: 'flex-start', color: tokens.color.text.muted, backgroundColor: tokens.color.surface.inset, paddingHorizontal: 8, paddingVertical: 4, borderRadius: tokens.radius.pill, overflow: 'hidden', textTransform: 'uppercase', letterSpacing: 1.5, fontSize: tokens.type['label'], fontWeight: '700' },
  title: { fontSize: tokens.type['title'], fontWeight: '700', letterSpacing: -1, color: tokens.color.text.primary, marginTop: 6 },
  content: { gap: 16, paddingBottom: 32 },
  resultCard: { backgroundColor: tokens.color.surface.panel, borderRadius: tokens.radius.panel, borderWidth: 1, borderColor: tokens.color.surface.inset, padding: 22, boxShadow: '0 3px 10px rgba(0,0,0,0.06)', elevation: 2 },
  resultHeader: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', marginBottom: 14 },
  guestName: { fontSize: 26, fontWeight: '700', color: tokens.color.text.primary, letterSpacing: -0.7 },
  guestMeta: { color: tokens.color.text.muted, fontSize: tokens.type['body'], marginTop: 4 },
  divider: { borderTopWidth: 1, borderTopColor: tokens.color.surface.inset, marginVertical: 20 },
  // Door controls keep the 56 px field height from the design system.
  doorButton: { minHeight: tokens.size.field },
  notice: { flexDirection: 'row', alignItems: 'center', gap: 10, backgroundColor: tokens.color.surface.inset, borderRadius: 18, padding: 16 },
  noticeText: { flex: 1, color: tokens.color.text.secondary, lineHeight: 20 },
  errorText: { color: tokens.color.status.danger, fontWeight: '700', lineHeight: 20 },
});
