import { useThemeTokens, useThemedStyles } from '@/theme/ThemeProvider';
import type { Tokens } from '@/theme/tokens';
import { useLocalSearchParams } from 'expo-router';
import * as MediaLibrary from 'expo-media-library';
import * as Sharing from 'expo-sharing';
import { Calendar, ChevronLeft, MapPin, Share2 } from 'lucide-react-native';
import { useEffect, useRef, useState } from 'react';
import { Alert, Pressable, ScrollView, Share, StyleSheet, Text, View } from 'react-native';
import QRCode from 'react-native-qrcode-svg';
import { captureRef } from 'react-native-view-shot';

import { formatShowTime } from '@/modules/showTime/showTime';
import { ApiError } from '@/api/client';
import { getTicket } from '@/api/tickets';
import type { TicketDTO } from '@/api/types';
import { safeBack } from '@/navigation/safeBack';
import { useAtFront } from '@/navigation/useScreenData';
import { findSavedTicket, saveTicketToWallet, type SavedTicket } from '@/tickets/walletStore';
import { Pill } from '@/ui/Pill';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { SpokenText } from '@/ui/SpokenText';
import {
  ticketJourneyArrivalNotes,
  ticketJourneyShowsCode,
  ticketJourneyTicketBadge,
  ticketJourneyTone,
  ticketLookupInput,
  ticketOfflineNote,
} from '@/modules/tickets/ticketJourney';

export default function TicketScreen() {
  const tokens = useThemeTokens();
  const styles = useThemedStyles(createStyles);

  const params = useLocalSearchParams<{ code?: string; checkout?: string }>();
  const code = typeof params.code === 'string' ? ticketLookupInput(params.code) : '';
  const checkoutState = typeof params.checkout === 'string' ? params.checkout : '';
  const [loaded, setLoaded] = useState<TicketDTO | null>(null);
  const [saved, setSaved] = useState<SavedTicket | null>(null);
  const [attempt, setAttempt] = useState(0);
  const [loading, setLoading] = useState(Boolean(code));
  const [offline, setOffline] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [savingImage, setSavingImage] = useState(false);
  const passRef = useRef<View>(null);
  // The copy on this phone fills in while the server has not answered, or cannot be reached.
  const ticket = [loaded, saved].find((candidate) => candidate?.code === code) ?? null;

  // A guest who comes back from paying looks at this screen again.
  useAtFront(() => setAttempt((current) => current + 1));

  useEffect(() => {
    if (attempt === 0) return;
    let cancelled = false;

    async function load() {
      setError(null);
      setOffline(false);
      if (!code) {
        setError('Enter a ticket code from the Tickets tab.');
        setLoading(false);
        return;
      }

      setLoading(true);
      const copy = await findSavedTicket(code);
      if (cancelled) return;
      setSaved(copy);

      try {
        const answer = await getTicket(code);
        if (cancelled) return;
        setLoaded(answer);
        await saveTicketToWallet(answer);
      } catch (caught) {
        if (cancelled) return;
        if (caught instanceof ApiError && caught.status === 404) {
          setLoaded(null);
          setSaved(null);
          setError('No ticket has this code.');
        } else {
          setOffline(true);
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    }

    void load();

    return () => {
      cancelled = true;
    };
  }, [code, attempt]);

  async function shareTicket() {
    if (!ticket?.ticketUrl) return;
    await Share.share({
      title: `Ticket ${ticket.code}`,
      message: `Ticket ${ticket.code}: ${ticket.ticketUrl}`,
      url: ticket.ticketUrl,
    });
  }

  function openShareMenu() {
    if (!ticket) return;
    Alert.alert('Share ticket', `Ticket ${ticket.code}`, [
      { text: 'Share link', onPress: () => void shareTicket() },
      { text: 'Share image', onPress: () => void shareTicketImage() },
      { text: savingImage ? 'Saving…' : 'Save image', onPress: () => void saveTicketImage() },
      { text: 'Cancel', style: 'cancel' },
    ]);
  }

  async function captureTicketImage() {
    if (!ticket || !passRef.current) return null;
    return captureRef(passRef, {
      format: 'png',
      quality: 1,
      result: 'tmpfile',
    });
  }

  async function shareTicketImage() {
    setNotice(null);
    setError(null);
    try {
      const uri = await captureTicketImage();
      if (!uri) return;
      if (!(await Sharing.isAvailableAsync())) {
        setError('Image sharing is not available on this device.');
        return;
      }
      await Sharing.shareAsync(uri, {
        mimeType: 'image/png',
        dialogTitle: `Share ticket ${ticket?.code ?? ''}`,
        UTI: 'public.png',
      });
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to share ticket image');
    }
  }

  async function saveTicketImage() {
    setSavingImage(true);
    setNotice(null);
    setError(null);
    try {
      const uri = await captureTicketImage();
      if (!uri) return;
      const permission = await MediaLibrary.requestPermissionsAsync();
      if (!permission.granted) {
        setError('Photo library permission is required to save the ticket image.');
        return;
      }
      await MediaLibrary.saveToLibraryAsync(uri);
      setNotice('Ticket image saved to your photo library.');
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to save ticket image');
    } finally {
      setSavingImage(false);
    }
  }

  return (
    <View style={styles.screen}>
      <View style={styles.header}>
        <Pressable accessibilityRole="button" accessibilityLabel="Back" onPress={() => safeBack('/tickets')} style={styles.backButton}>
          <ChevronLeft size={24} color={tokens.color.text.primary} />
        </Pressable>
        <Text style={styles.title}>Ticket</Text>
      </View>

      <ScrollView contentContainerStyle={styles.content}>
        {loading ? <Text style={styles.stateText}>{ticket ? 'Checking for changes…' : 'Loading ticket…'}</Text> : null}
        {offline ? <SpokenText style={ticket ? styles.stateText : styles.errorText}>{ticketOfflineNote(ticket !== null, saved?.savedAt)}</SpokenText> : null}
        {error ? <SpokenText style={styles.errorText}>{error}</SpokenText> : null}
        {notice ? <SpokenText style={styles.successText}>{notice}</SpokenText> : null}
        {checkoutState === 'success' ? <Text style={styles.successText}>Checkout complete. If payment still shows pending, refresh in a moment while Stripe confirms.</Text> : null}
        {checkoutState === 'cancelled' ? <Text style={styles.errorText}>Checkout was cancelled. Your ticket is not paid yet.</Text> : null}

        <View ref={passRef} collapsable={false} style={styles.ticketCard}>
          <View style={styles.cardHeader}>
            {ticket ? <Pill tone={ticketJourneyTone(ticket)}>{ticketJourneyTicketBadge(ticket)}</Pill> : <Pill>Ticket</Pill>}
            <Pressable accessibilityRole="button" accessibilityLabel="Share this ticket" disabled={!ticket} onPress={openShareMenu} style={styles.circleBadge}><Share2 size={22} color={tokens.color.text.primary} /></Pressable>
          </View>
          <Text style={styles.eventTitle}>{ticket ? ticket.show?.title ?? `Ticket ${ticket.code}` : 'Ticket lookup'}</Text>
          <Text style={styles.subtitle}>{ticket?.displayName || ticket?.email || 'Load a ticket by code'}</Text>

          <View style={styles.metaList}>
            {ticket?.show ? (
              <>
                <View style={styles.metaRow}><Calendar size={18} color={tokens.color.text.muted} /><Text style={styles.metaText}>{ticket.eventPostponed ? `Postponed. It was planned for ${formatShowTime(ticket.show.startsAt, ticket.show.timeZone)}.` : formatShowTime(ticket.show.startsAt, ticket.show.timeZone)}</Text></View>
                {ticket.show.movedFrom && !ticket.eventPostponed ? <Text style={styles.metaText}>The date changed. It was planned for {formatShowTime(ticket.show.movedFrom, ticket.show.timeZone)}.</Text> : null}
                <View style={styles.metaRow}><MapPin size={18} color={tokens.color.text.muted} /><Text style={styles.metaText}>{ticket.show.locationDisplay}</Text></View>
              </>
            ) : null}
            <Text style={styles.metaText}>Payment: {ticket?.paymentStatus ?? '—'}</Text>
            <Text style={styles.metaText}>Status: {ticket?.status ?? '—'}</Text>
          </View>

          <View style={styles.dashedRule} />

          <View style={styles.qrBlock}>
            <View style={styles.qrBox}>
              {ticket && ticketJourneyShowsCode(ticket) ? <QRCode value={ticket.code} size={196} quietZone={14} color="#000000" backgroundColor="#ffffff" /> : <Text style={styles.qrPlaceholder}>{ticket ? 'No entry code' : 'QR'}</Text>}
            </View>
            <Text style={styles.ticketCode}>{ticket ? ticket.code : 'NO-CODE'}</Text>
          </View>
        </View>

        <View style={styles.notesCard}>
          <Text style={styles.notesTitle}>Arrival notes</Text>
          <Text style={styles.notesText}>{ticket ? ticketJourneyArrivalNotes(ticket) : 'Show this QR code or ticket code at the door. Staff scanners read the ticket code embedded in the QR pass.'}</Text>
          {loaded?.code === code && loaded.refundPolicy ? <Text style={styles.notesText}>Refunds: {loaded.refundPolicy}</Text> : null}
          {code ? (
            <View style={styles.ticketActions}>
              <PrimaryButton busy={loading} onPress={() => setAttempt(attempt + 1)} style={styles.refreshButton} label={ticket ? 'Refresh ticket' : 'Try again'} />
            </View>
          ) : null}
        </View>
      </ScrollView>
    </View>
  );
}

const createStyles = (tokens: Tokens) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: tokens.color.surface.inset, padding: 24, paddingTop: 56 },
  header: { flexDirection: 'row', alignItems: 'center', gap: 16, marginBottom: 24 },
  backButton: { width: 40, height: 40, borderRadius: 20, backgroundColor: tokens.color.surface.panel, alignItems: 'center', justifyContent: 'center' },
  title: { fontSize: 28, fontWeight: '700', letterSpacing: -0.8, color: tokens.color.text.primary },
  content: { gap: 20, paddingBottom: 32 },
  stateText: { color: tokens.color.text.muted, fontWeight: '700' },
  errorText: { color: tokens.color.status.danger, fontWeight: '700', lineHeight: 20 },
  successText: { color: tokens.color.status.success, fontWeight: '700', lineHeight: 20 },
  ticketCard: { backgroundColor: tokens.color.surface.panel, borderRadius: tokens.radius.hero, padding: 24, boxShadow: '0 2px 8px rgba(0,0,0,0.08)', elevation: 2 },
  cardHeader: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', marginBottom: 18 },
  circleBadge: { width: 48, height: 48, borderRadius: tokens.radius.card, backgroundColor: tokens.color.surface.panel, alignItems: 'center', justifyContent: 'center', boxShadow: '0 1px 4px rgba(0,0,0,0.08)', elevation: 1 },
  eventTitle: { fontSize: 26, fontWeight: '700', letterSpacing: -0.7, color: tokens.color.text.primary, marginBottom: 4 },
  subtitle: { color: tokens.color.text.muted, marginBottom: 24, fontSize: 14 },
  metaList: { gap: 12, marginBottom: 24 },
  metaRow: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  metaText: { color: tokens.color.text.secondary, fontWeight: '600', fontSize: 14, flexShrink: 1 },
  dashedRule: { borderTopWidth: 2, borderStyle: 'dashed', borderColor: tokens.color.border.subtle, marginVertical: 20 },
  qrBlock: { alignItems: 'center', justifyContent: 'center', paddingVertical: 10 },
  qrBox: { width: 208, height: 208, borderRadius: 20, backgroundColor: tokens.color.surface.panel, borderWidth: 1, borderColor: tokens.color.border.subtle, alignItems: 'center', justifyContent: 'center', marginBottom: 16 },
  qrPlaceholder: { color: tokens.color.text.muted, fontWeight: '700', letterSpacing: 4 },
  ticketCode: { fontFamily: 'monospace', color: tokens.color.text.muted, letterSpacing: 3, fontSize: 14, maxWidth: '100%', textAlign: 'center' },
  notesCard: { backgroundColor: tokens.color.surface.panel, borderRadius: 22, padding: 20 },
  notesTitle: { color: tokens.color.text.primary, fontSize: 20, fontWeight: '700', marginBottom: 8 },
  notesText: { color: tokens.color.text.secondary, lineHeight: 22 },
  ticketActions: { flexDirection: 'row', flexWrap: 'wrap', gap: 10, marginTop: 14 },
  refreshButton: { alignSelf: 'flex-start' },
});
