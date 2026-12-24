import { useThemeTokens, useThemedStyles } from '@/theme/ThemeProvider';
import type { Tokens } from '@/theme/tokens';
import { Link, useLocalSearchParams } from 'expo-router';
import { ChevronLeft, CircleAlert, CircleCheck, ExternalLink, Image as ImageIcon, ListChecks, ShieldCheck, Ticket, UserPlus } from 'lucide-react-native';
import { useEffect, useMemo, useState } from 'react';
import { Linking, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';

import { formatShowDay, formatShowHour } from '@/modules/showTime/showTime';
import { createTestTicket, getEvent, listEventRoles, listEventStaffing } from '@/api/staff';
import type { EventDTO, EventRoleDTO, EventStaffingItemDTO } from '@/api/types';
import { safeBack } from '@/navigation/safeBack';
import { isPublishedEvent } from '@/events/eventLifecycle';
import { saveTicketToWallet } from '@/tickets/walletStore';
import { PrimaryButton } from '@/ui/PrimaryButton';

type ChecklistItem = {
  key: string;
  label: string;
  detail: string;
  done: boolean;
  actionLabel: string;
  href?: { pathname: string; params: Record<string, string> };
  externalUrl?: string;
  icon: typeof CircleCheck;
};

export default function ReadinessScreen() {
  const tokens = useThemeTokens();
  const styles = useThemedStyles(createStyles);

  const params = useLocalSearchParams<{ eventId?: string }>();
  const eventID = typeof params.eventId === 'string' ? params.eventId : '';
  const [event, setEvent] = useState<EventDTO | null>(null);
  const [roles, setRoles] = useState<EventRoleDTO[]>([]);
  const [staffing, setStaffing] = useState<EventStaffingItemDTO[]>([]);
  const [loading, setLoading] = useState(Boolean(eventID));
  const [creatingTicket, setCreatingTicket] = useState(false);
  const [error, setError] = useState<string | null>(eventID ? null : 'Missing event ID. Open readiness from Staff mode.');
  const [notice, setNotice] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    async function load() {
      if (!eventID) return;
      setLoading(true);
      setError(null);
      try {
        const [loadedEvent, loadedRoles, loadedStaffing] = await Promise.all([
          getEvent(eventID),
          listEventRoles(eventID).catch(() => []),
          listEventStaffing(eventID).catch(() => []),
        ]);
        if (!cancelled) {
          setEvent(loadedEvent);
          setRoles(loadedRoles);
          setStaffing(loadedStaffing);
        }
      } catch (caught) {
        if (!cancelled) setError(caught instanceof Error ? caught.message : 'Unable to load readiness checklist');
      } finally {
        if (!cancelled) setLoading(false);
      }
    }
    void load();
    return () => {
      cancelled = true;
    };
  }, [eventID]);

  const checklist = useMemo(() => buildChecklist(event, roles, staffing), [event, roles, staffing]);
  const doneCount = checklist.filter((item) => item.done).length;
  const readinessPercent = checklist.length > 0 ? Math.round((doneCount / checklist.length) * 100) : 0;

  async function reserveTestTicket() {
    if (!event) return;
    setCreatingTicket(true);
    setError(null);
    setNotice(null);
    try {
      const ticket = await createTestTicket(event.id);
      await saveTicketToWallet(ticket);
      const refreshed = await getEvent(event.id);
      setEvent(refreshed);
      setNotice(`Test ticket created: ${ticket.code}`);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to create test ticket');
    } finally {
      setCreatingTicket(false);
    }
  }

  return (
    <View style={styles.screen}>
      <View style={styles.header}>
        <Pressable onPress={() => safeBack('/staff')} style={styles.backButton}>
          <ChevronLeft size={24} color={tokens.color.text.primary} />
        </Pressable>
        <View style={styles.headerCopy}>
          <Text style={styles.kicker}>Rehearsal setup</Text>
          <Text style={styles.title}>Readiness</Text>
          <Text style={styles.subtitle}>{event ? `${formatShowDay(event.startsAt, event.timeZone)} • ${formatShowHour(event.startsAt, event.timeZone)}` : 'Organizer checklist'}</Text>
        </View>
      </View>

      <ScrollView contentContainerStyle={styles.content}>
        {loading ? <Text style={styles.message}>Loading checklist…</Text> : null}
        {error ? <Text style={styles.error}>{error}</Text> : null}
        {notice ? <Text style={styles.notice}>{notice}</Text> : null}

        <View style={styles.summaryCard}>
          <Text style={styles.summaryLabel}>Setup score</Text>
          <Text style={styles.summaryValue}>{readinessPercent}%</Text>
          <Text style={styles.summaryBody}>{event?.title ?? 'Select an event from Staff mode to see setup progress.'}</Text>
          <View style={styles.progressTrack}><View style={[styles.progressFill, { width: `${readinessPercent}%` }]} /></View>
          <Text style={styles.summaryMeta}>{doneCount} of {checklist.length} checks complete</Text>
        </View>

        <View style={styles.quickActions}>
          {event ? (
            <>
              <Link href={{ pathname: '/event-edit', params: { eventId: event.id, workspaceId: event.workspaceId } }} style={styles.quickAction}>Edit event</Link>
              <PrimaryButton busy={creatingTicket} onPress={() => void reserveTestTicket()} label={creatingTicket ? 'Creating…' : 'Create test ticket'} />
              {event.publicSlug ? <Link href={{ pathname: '/event-detail', params: { slug: event.publicSlug } }} style={styles.quickAction}>Mobile preview</Link> : null}
              {event.publicUrl ? <Text onPress={() => void Linking.openURL(event.publicUrl!)} style={styles.quickAction}>Web preview</Text> : null}
            </>
          ) : null}
        </View>

        <View style={styles.panel}>
          <Text style={styles.sectionTitle}>Checklist</Text>
          {checklist.map((item) => <ChecklistRow key={item.key} item={item} />)}
        </View>

        <View style={styles.panel}>
          <Text style={styles.sectionTitle}>Rehearsal notes</Text>
          <Text style={styles.bodyText}>Rehearsal: finish setup, reserve one test ticket, open its QR pass, then confirm staff can find it from Door or Scanner.</Text>
        </View>
      </ScrollView>
    </View>
  );
}

function ChecklistRow({ item }: { item: ChecklistItem }) {
  const tokens = useThemeTokens();
  const styles = useThemedStyles(createStyles);

  const Icon = item.icon;
  const indicatorStyle = item.done ? styles.itemIconDone : styles.itemIconOpen;
  const iconColor = item.done ? tokens.color.status.success : tokens.color.status.warning;
  const content = (
    <View style={styles.itemActionInner}>
      <Text style={styles.itemActionText}>{item.actionLabel}</Text>
      {item.externalUrl ? <ExternalLink size={14} color={tokens.color.status.info} /> : null}
    </View>
  );

  return (
    <View style={styles.itemRow}>
      <View style={[styles.itemIcon, indicatorStyle]}><Icon size={20} color={iconColor} /></View>
      <View style={styles.itemCopy}>
        <Text style={styles.itemLabel}>{item.label}</Text>
        <Text style={styles.itemDetail}>{item.detail}</Text>
        {item.href ? <Link href={item.href} style={styles.itemAction}>{content}</Link> : null}
        {item.externalUrl ? <Text onPress={() => void Linking.openURL(item.externalUrl!)} style={styles.itemAction}>{content}</Text> : null}
      </View>
    </View>
  );
}

function buildChecklist(event: EventDTO | null, roles: EventRoleDTO[], staffing: EventStaffingItemDTO[]): ChecklistItem[] {
  const editHref = event ? { pathname: '/event-edit', params: { eventId: event.id, workspaceId: event.workspaceId } } : undefined;
  const rolesHref = event ? { pathname: '/roles', params: { eventId: event.id } } : undefined;
  const staffingHref = event ? { pathname: '/run-of-show', params: { eventId: event.id } } : undefined;
  const doorHref = event ? { pathname: '/door', params: { eventId: event.id } } : undefined;
  const detailsComplete = Boolean(event?.title && event.publicDescription && event.locationDisplay && event.startsAt);
  const ticketingReady = Boolean(event && event.ticketAllocation > 0 && (event.pricingMode === 'free' || event.ticketPriceCents > 0));
  const hasHero = Boolean(event?.imageUrl);
  const published = isPublishedEvent(event?.status);
  const hasTestTicket = Boolean(event && event.reservedCount > 0);
  const hasRoles = roles.some((role) => role.active);
  const hasRunOfShow = staffing.length > 0;
  const scannerReady = hasTestTicket;

  return [
    {
      key: 'details',
      label: 'Event details complete',
      detail: detailsComplete ? 'Title, date, description, and location are present.' : 'Add title, date, location, and attendee description.',
      done: detailsComplete,
      actionLabel: 'Edit basics',
      href: editHref,
      icon: detailsComplete ? CircleCheck : CircleAlert,
    },
    {
      key: 'image',
      label: 'Hero image uploaded',
      detail: hasHero ? 'Public event cards have an image.' : 'Upload an image or paste an image URL. Public event cards show it.',
      done: hasHero,
      actionLabel: 'Manage image',
      href: editHref,
      icon: hasHero ? CircleCheck : ImageIcon,
    },
    {
      key: 'tickets',
      label: 'Ticket settings ready',
      detail: ticketingReady ? `${event?.ticketAllocation ?? 0} ${event?.pricingMode === 'free' ? 'free' : 'paid'} tickets configured.` : 'Set capacity and a valid free/fixed price.',
      done: ticketingReady,
      actionLabel: 'Edit tickets',
      href: editHref,
      icon: ticketingReady ? CircleCheck : Ticket,
    },
    {
      key: 'published',
      label: 'Public page published',
      detail: published ? 'The public event page is available.' : 'Publish when the rehearsal event is ready for attendee testing.',
      done: published,
      actionLabel: published ? 'Open public page' : 'Publish event',
      href: published && event?.publicSlug ? { pathname: '/event-detail', params: { slug: event.publicSlug } } : editHref,
      externalUrl: published && event?.publicUrl ? event.publicUrl : undefined,
      icon: published ? CircleCheck : ExternalLink,
    },
    {
      key: 'test-ticket',
      label: 'Test ticket reserved',
      detail: hasTestTicket ? `${event?.reservedCount ?? 0} ticket(s) reserved for this event.` : 'Create a rehearsal ticket here or reserve from the public page.',
      done: hasTestTicket,
      actionLabel: event?.publicSlug ? 'Open attendee flow' : 'Publish first',
      href: event?.publicSlug ? { pathname: '/event-detail', params: { slug: event.publicSlug } } : editHref,
      icon: hasTestTicket ? CircleCheck : Ticket,
    },
    {
      key: 'roles',
      label: 'Roles configured',
      detail: hasRoles ? `${roles.length} role(s) configured.` : 'Create at least one role if this event has collaborators or applicants.',
      done: hasRoles,
      actionLabel: 'Manage roles',
      href: rolesHref,
      icon: hasRoles ? CircleCheck : UserPlus,
    },
    {
      key: 'run-of-show',
      label: 'Run-of-show started',
      detail: hasRunOfShow ? `${staffing.length} timeline item(s) created.` : 'Add at least one setup or event-day task.',
      done: hasRunOfShow,
      actionLabel: 'Open run of show',
      href: staffingHref,
      icon: hasRunOfShow ? CircleCheck : ListChecks,
    },
    {
      key: 'scanner',
      label: 'Door rehearsal possible',
      detail: scannerReady ? 'A reserved ticket exists, so Door/Scanner can be tested.' : 'Reserve a test ticket before rehearsing door lookup/check-in.',
      done: scannerReady,
      actionLabel: 'Open Door',
      href: doorHref,
      icon: scannerReady ? CircleCheck : ShieldCheck,
    },
  ];
}

const createStyles = (tokens: Tokens) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: tokens.color.surface.panel },
  header: { flexDirection: 'row', alignItems: 'center', gap: 16, padding: 24, paddingTop: 56, paddingBottom: 12 },
  backButton: { width: 40, height: 40, borderRadius: 20, backgroundColor: tokens.color.surface.inset, alignItems: 'center', justifyContent: 'center' },
  headerCopy: { flex: 1 },
  kicker: { alignSelf: 'flex-start', color: tokens.color.text.muted, backgroundColor: tokens.color.surface.inset, paddingHorizontal: 8, paddingVertical: 4, borderRadius: tokens.radius.pill, overflow: 'hidden', textTransform: 'uppercase', letterSpacing: 1.5, fontSize: tokens.type['label'], fontWeight: '700' },
  title: { fontSize: tokens.type['title'], fontWeight: '700', letterSpacing: -1, color: tokens.color.text.primary, marginTop: 6 },
  subtitle: { color: tokens.color.text.muted, fontWeight: '700', marginTop: 4 },
  content: { gap: 18, padding: 24, paddingTop: 8, paddingBottom: 40 },
  message: { color: tokens.color.text.muted, fontWeight: '700' },
  error: { color: tokens.color.status.danger, fontWeight: '700', lineHeight: 20 },
  notice: { color: tokens.color.status.success, fontWeight: '700', lineHeight: 20 },
  summaryCard: { backgroundColor: tokens.color.action.primary, borderRadius: tokens.radius.panel, padding: 22, gap: 10 },
  summaryLabel: { color: tokens.color.text.inverse, fontSize: tokens.type['label'], fontWeight: '700', textTransform: 'uppercase', letterSpacing: 1.2 },
  summaryValue: { color: tokens.color.text.inverse, fontSize: 48, fontWeight: '700', letterSpacing: -2 },
  summaryBody: { color: tokens.color.text.inverse, fontWeight: '700', lineHeight: 21 },
  summaryMeta: { color: tokens.color.text.inverse, fontWeight: '700' },
  progressTrack: { height: 8, borderRadius: tokens.radius.pill, overflow: 'hidden', backgroundColor: 'rgba(255,255,255,0.14)' },
  progressFill: { height: '100%', borderRadius: tokens.radius.pill, backgroundColor: tokens.color.status.success },
  quickActions: { flexDirection: 'row', flexWrap: 'wrap', gap: 10 },
  quickAction: { backgroundColor: tokens.color.statusSurface.info, color: tokens.color.status.info, borderRadius: tokens.radius.pill, overflow: 'hidden', paddingHorizontal: 14, paddingVertical: 10, fontWeight: '700' },
  panel: { backgroundColor: tokens.color.surface.inset, borderRadius: tokens.radius.panel, padding: 20, gap: 16 },
  sectionTitle: { color: tokens.color.text.primary, fontSize: 20, fontWeight: '700' },
  bodyText: { color: tokens.color.text.secondary, lineHeight: 22, fontWeight: '600' },
  itemRow: { flexDirection: 'row', gap: 14, paddingVertical: 4 },
  itemIcon: { width: 42, height: 42, borderRadius: 21, alignItems: 'center', justifyContent: 'center' },
  itemIconDone: { backgroundColor: tokens.color.statusSurface.success },
  itemIconOpen: { backgroundColor: tokens.color.statusSurface.warning },
  itemCopy: { flex: 1, gap: 5 },
  itemLabel: { color: tokens.color.text.primary, fontWeight: '700', fontSize: 16 },
  itemDetail: { color: tokens.color.text.muted, fontWeight: '600', lineHeight: 20 },
  itemAction: { alignSelf: 'flex-start', marginTop: 4, backgroundColor: tokens.color.surface.panel, borderColor: tokens.color.border.subtle, borderWidth: 1, borderRadius: tokens.radius.pill, overflow: 'hidden', paddingHorizontal: 12, paddingVertical: 8 },
  itemActionInner: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  itemActionText: { color: tokens.color.text.primary, fontWeight: '700' },
});
