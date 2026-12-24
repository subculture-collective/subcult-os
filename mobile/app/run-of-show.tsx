import { useThemeTokens, useThemedStyles } from '@/theme/ThemeProvider';
import type { Tokens } from '@/theme/tokens';
import { useLocalSearchParams, useRouter } from 'expo-router';
import { CheckCircle2, ChevronLeft, Circle, Clock, Plus, X } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';

import { createEventStaffing, getEvent, listEventStaffing, updateEventStaffing, updateEventStaffingStatus } from '@/api/staff';
import type { EventStaffingItemDTO } from '@/api/types';
import { useAuth } from '@/auth/AuthContext';
import { isClosedEvent } from '@/events/eventLifecycle';
import { canManageCrew, workspaceOfEvent } from '@/modules/staff/staffOperatorModel';
import { safeBack } from '@/navigation/safeBack';
import { useScreenData } from '@/navigation/useScreenData';
import { ConfirmAction } from '@/ui/ConfirmAction';
import { Field } from '@/ui/Field';
import { LoadProblem } from '@/ui/LoadProblem';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { SpokenText } from '@/ui/SpokenText';
import {
	buildCreateRunOfShowPayload,
	buildUpdateRunOfShowPayload,
	cancelStaffingQuestion,
	emptyRunOfShowForm,
	isRunOfShowTimeRangeValid,
	movedStaffingNote,
	parseOptionalDateTime,
	reopenedStaffingStatus,
	sortRunOfShowItems,
	staffingHolderLabel,
	staffingStatusLabel,
	withRunOfShowItem,
} from '@/modules/runOfShow/runOfShowModel';
import { formatShowClock, toInputValue } from '@/modules/showTime/showTime';

export default function RunOfShowScreen() {
  const tokens = useThemeTokens();
  const styles = useThemedStyles(createStyles);

  const router = useRouter();
  const params = useLocalSearchParams<{ eventId?: string }>();
  const eventID = typeof params.eventId === 'string' ? params.eventId : '';
  const { user } = useAuth();
  const { data, loadedAt, loading, error: loadError, reload, change } = useScreenData(eventID, async () => {
    const [event, items] = await Promise.all([getEvent(eventID), listEventStaffing(eventID)]);
    return { event, items: sortRunOfShowItems(items) };
  });
  const event = data?.event ?? null;
  const items = data?.items ?? [];
  const canManage = canManageCrew(workspaceOfEvent(user?.workspaces, event)) && !isClosedEvent(event?.status);
  const [error, setError] = useState<string | null>(eventID ? null : 'Missing event ID. Open Run of Show from Staff mode.');
  const [updatingID, setUpdatingID] = useState<string | null>(null);
  const [cancellingID, setCancellingID] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [editingID, setEditingID] = useState<string | null>(null);
  const [form, setForm] = useState(emptyRunOfShowForm());
  const editedItem = items.find((item) => item.id === editingID);

  function showSaved(saved: EventStaffingItemDTO) {
    change((current) => ({ ...current, items: withRunOfShowItem(current.items, saved) }));
  }

  async function updateStatus(item: EventStaffingItemDTO, status: EventStaffingItemDTO['status']) {
    if (!eventID || updatingID) return;
    setUpdatingID(item.id);
    setError(null);
    try {
      showSaved(await updateEventStaffingStatus(eventID, item.id, status));
      setCancellingID(null);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to update staffing item');
    } finally {
      setUpdatingID(null);
    }
  }

  function typedTimes(timeZone: string | null) {
    return {
      startsAt: parseOptionalDateTime(form.startsAt, timeZone, editedItem?.startsAt),
      endsAt: parseOptionalDateTime(form.endsAt, timeZone, editedItem?.endsAt),
    };
  }

  /** Says who is told about the times in the form, unless they cannot be read yet. */
  function movedNote() {
    if (!event || !editedItem) return null;
    const { startsAt, endsAt } = typedTimes(event.timeZone);
    return startsAt === false || endsAt === false ? null : movedStaffingNote(editedItem, startsAt, endsAt);
  }

  async function saveForm() {
    if (!event || creating) return;
    const title = form.title.trim();
    if (!title) {
      setError('Title is required for a run-of-show item.');
      return;
    }
    const { startsAt, endsAt } = typedTimes(event.timeZone);
    if (startsAt === false || endsAt === false) {
      setError('Use date/time like 2026-06-19 21:00, or leave it blank.');
      return;
    }
    if (!isRunOfShowTimeRangeValid(startsAt, endsAt)) {
      setError('End time must be after start time.');
      return;
    }
    setCreating(true);
    setError(null);
    try {
      if (editingID) {
        showSaved(await updateEventStaffing(eventID, editingID, buildUpdateRunOfShowPayload({ title, notes: form.notes, participantRequirements: form.participantRequirements }, startsAt, endsAt)));
        stopEditing();
      } else {
        showSaved(await createEventStaffing(eventID, buildCreateRunOfShowPayload(form, startsAt, endsAt)));
        setForm(emptyRunOfShowForm());
      }
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to save run-of-show item');
    } finally {
      setCreating(false);
    }
  }

  function startEditing(item: EventStaffingItemDTO) {
    setEditingID(item.id);
    setForm({
      title: item.title,
      kind: item.kind,
      notes: item.notes,
		participantRequirements: item.participantRequirements,
      startsAt: toInputValue(item.startsAt ?? '', event?.timeZone),
      endsAt: toInputValue(item.endsAt ?? '', event?.timeZone),
    });
    setError(null);
  }

  function stopEditing() {
    setEditingID(null);
    setForm(emptyRunOfShowForm());
  }

  const note = movedNote();

  return (
    <View style={styles.screen}>
      <View style={styles.header}>
        <Pressable accessibilityRole="button" accessibilityLabel="Back" onPress={() => safeBack('/staff')} style={styles.backButton}>
          <ChevronLeft size={24} color={tokens.color.text.primary} />
        </Pressable>
        <Text style={styles.title}>Run of Show</Text>
      </View>
      <ScrollView style={styles.scroller} contentContainerStyle={styles.timeline}>
        {eventID ? <Pressable accessibilityRole="link" onPress={() => router.push({ pathname: '/input-list', params: { eventId: eventID } })} style={styles.actionButton}><Text style={styles.actionButtonText}>Open private input list / tech sheets</Text></Pressable> : null}
        {canManage ? (
          <View style={styles.createPanel}>
            <View style={styles.panelHeaderRow}>
              <Text style={styles.panelTitle}>{editingID ? 'Edit run-of-show item' : 'Add run-of-show item'}</Text>
              {editingID ? (
                <Pressable accessibilityRole="button" accessibilityLabel="Stop editing" onPress={stopEditing} style={styles.cancelEditButton}>
                  <X size={16} color={tokens.color.text.muted} />
                </Pressable>
              ) : null}
            </View>
            <Field
              value={form.title}
              onChangeText={(value) => setForm((current) => ({ ...current, title: value }))}
              label="Title"
            />
            <Field
              value={form.participantRequirements}
              onChangeText={(value) => setForm((current) => ({ ...current, participantRequirements: value }))}
              label="Participant requirements"
              placeholder="Shared with the assigned person through their participant portal"
              multiline
              style={styles.notesInput}
            />
            <View style={styles.kindRow}>
              <KindButton label="Task" selected={form.kind === 'task'} disabled={Boolean(editingID)} onPress={() => setForm((current) => ({ ...current, kind: 'task' }))} />
              <KindButton label="Shift" selected={form.kind === 'shift'} disabled={Boolean(editingID)} onPress={() => setForm((current) => ({ ...current, kind: 'shift' }))} />
            </View>
            <View style={styles.timeInputsRow}>
              <Field
                value={form.startsAt}
                onChangeText={(value) => setForm((current) => ({ ...current, startsAt: value }))}
                label="Starts at"
                containerStyle={styles.timeInput}
              />
              <Field
                value={form.endsAt}
                onChangeText={(value) => setForm((current) => ({ ...current, endsAt: value }))}
                label="Ends at"
                containerStyle={styles.timeInput}
              />
            </View>
            <Field
              value={form.notes}
              onChangeText={(value) => setForm((current) => ({ ...current, notes: value }))}
              label="Operator notes"
              multiline
              style={styles.notesInput}
            />
            {note ? <SpokenText style={styles.noteText}>{note}</SpokenText> : null}
            <PrimaryButton busy={creating} disabled={!event} onPress={() => void saveForm()} icon={<Plus size={18} color={tokens.color.text.inverse} />} label={creating ? 'Saving…' : editingID ? 'Save changes' : 'Add item'} />
            <Text style={styles.helpText}>{editingID ? 'Kind cannot be changed after creation yet. ' : ''}Times are optional. Write them like 2026-06-19 21:00, in {event?.timeZone ? `the show's time zone, ${event.timeZone.replaceAll('_', ' ')}` : 'the time zone of this phone'}.</Text>
          </View>
        ) : null}
        {loading ? <Text style={styles.message}>Loading run of show…</Text> : null}
        <LoadProblem error={loadError} loadedAt={loadedAt} onRetry={reload} />
        {error ? <SpokenText style={styles.error}>{error}</SpokenText> : null}
        {data && items.length === 0 ? <Text style={styles.message}>No staffing items yet.</Text> : null}
        {items.map((task) => (
          <View key={task.id} style={styles.taskRow}>
            <Text style={styles.time}>{task.startsAt ? formatShowClock(task.startsAt, event?.timeZone) : '—'}</Text>
            <View accessible accessibilityRole="image" accessibilityLabel={staffingStatusLabel(task.status)} style={styles.iconWrap}>{statusIcon(task.status, tokens)}</View>
            <View style={styles.taskBody}>
              <Text style={[styles.taskTitle, (task.status === 'completed' || task.status === 'cancelled') && styles.finishedTitle]}>{task.title}</Text>
              <Text style={styles.assignee}>{task.status === 'cancelled' ? staffingStatusLabel(task.status) : staffingHolderLabel(task)}</Text>
              {task.notes ? <Text style={styles.notes}>{task.notes}</Text> : null}
              {canManage ? (
                <View style={styles.actionsRow}>
                  {task.status === 'open' || task.status === 'assigned' ? (
                    <ItemAction label={updatingID === task.id ? 'Saving…' : 'Complete'} item={task.title} primary disabled={updatingID === task.id} onPress={() => void updateStatus(task, 'completed')} />
                  ) : (
                    <ItemAction label={updatingID === task.id ? 'Saving…' : 'Reopen'} item={task.title} disabled={updatingID === task.id} onPress={() => void updateStatus(task, reopenedStaffingStatus(task))} />
                  )}
                  <ItemAction label="Edit" item={task.title} disabled={updatingID === task.id} onPress={() => startEditing(task)} />
                  {task.status !== 'cancelled' ? <ItemAction label="Cancel…" item={task.title} disabled={updatingID === task.id} onPress={() => setCancellingID(task.id)} /> : null}
                </View>
              ) : null}
              {canManage && cancellingID === task.id && task.status !== 'cancelled' ? (
                <ConfirmAction question={cancelStaffingQuestion(task)} action={`Cancel ${task.kind}`} keep={`Keep ${task.kind}`} danger busy={updatingID === task.id} onConfirm={() => void updateStatus(task, 'cancelled')} onKeep={() => setCancellingID(null)} />
              ) : null}
            </View>
          </View>
        ))}
      </ScrollView>
    </View>
  );
}

function KindButton({ label, selected, disabled, onPress }: { label: string; selected: boolean; disabled?: boolean; onPress: () => void }) {

  const styles = useThemedStyles(createStyles);

  return (
    <Pressable accessibilityRole="radio" aria-checked={selected} disabled={disabled} onPress={onPress} style={[styles.kindButton, selected && styles.kindButtonActive, disabled && styles.kindButtonDisabled]}>
      <Text style={[styles.kindButtonText, selected && styles.kindButtonTextActive]}>{label}</Text>
    </Pressable>
  );
}

/** One of the things to do with an item. Its name says which item, because the same words stand under every one. */
function ItemAction({ label, item, primary, disabled, onPress }: { label: string; item: string; primary?: boolean; disabled: boolean; onPress: () => void }) {

  const styles = useThemedStyles(createStyles);

  return (
    <Pressable accessibilityRole="button" accessibilityLabel={`${label} ${item}`} disabled={disabled} onPress={onPress} style={primary ? styles.actionButton : styles.actionButtonMuted}>
      <Text style={primary ? styles.actionButtonText : styles.actionButtonMutedText}>{label}</Text>
    </Pressable>
  );
}

function statusIcon(status: string, tokens: Tokens) {
  if (status === 'completed') return <CheckCircle2 size={24} color={tokens.color.status.success} fill={tokens.color.surface.panel} />;
  if (status === 'cancelled') return <X size={24} color={tokens.color.text.muted} />;
  if (status === 'assigned') return <Clock size={24} color={tokens.color.status.info} fill={tokens.color.surface.panel} />;
  return <Circle size={24} color={tokens.color.border.strong} fill={tokens.color.surface.panel} />;
}

const createStyles = (tokens: Tokens) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: tokens.color.surface.panel, padding: 24, paddingTop: 64 },
  header: { flexDirection: 'row', alignItems: 'center', gap: 16, marginBottom: 32 },
  backButton: { width: 40, height: 40, borderRadius: 20, backgroundColor: tokens.color.surface.inset, alignItems: 'center', justifyContent: 'center' },
  title: { fontSize: 24, fontWeight: '700', letterSpacing: -0.8, color: tokens.color.text.primary },
  scroller: { flex: 1 },
  timeline: { gap: 28, paddingBottom: 96 },
  createPanel: { backgroundColor: tokens.color.surface.inset, borderRadius: tokens.radius.panel, padding: 18, gap: 12 },
  panelHeaderRow: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 12 },
  panelTitle: { color: tokens.color.text.primary, fontSize: 20, fontWeight: '700', letterSpacing: -0.3 },
  cancelEditButton: { width: 32, height: 32, borderRadius: tokens.radius.control, backgroundColor: tokens.color.surface.panel, alignItems: 'center', justifyContent: 'center' },
  notesInput: { minHeight: 96 },
  kindRow: { flexDirection: 'row', gap: 10 },
  kindButton: { flex: 1, borderRadius: tokens.radius.control, borderWidth: 1, borderColor: tokens.color.border.subtle, backgroundColor: tokens.color.surface.panel, paddingVertical: 13, alignItems: 'center' },
  kindButtonActive: { backgroundColor: tokens.color.action.primary, borderColor: tokens.color.text.primary },
  kindButtonDisabled: { opacity: 0.55 },
  kindButtonText: { color: tokens.color.text.primary, fontWeight: '700' },
  kindButtonTextActive: { color: tokens.color.text.inverse },
  timeInputsRow: { flexDirection: 'row', gap: 10 },
  timeInput: { flex: 1 },
  noteText: { color: tokens.color.text.primary, fontWeight: '700', lineHeight: 20 },
  helpText: { color: tokens.color.text.muted, fontSize: tokens.type['label'], lineHeight: 18 },
  message: { color: tokens.color.text.muted, fontWeight: '700' },
  error: { color: tokens.color.status.danger, fontWeight: '700', lineHeight: 20 },
  taskRow: { flexDirection: 'row', gap: 20, position: 'relative' },
  time: { width: 48, textAlign: 'right', color: tokens.color.text.muted, fontSize: tokens.type['label'], fontWeight: '700' },
  iconWrap: { marginTop: 2, backgroundColor: tokens.color.surface.panel, zIndex: 2 },
  taskBody: { flex: 1, paddingBottom: 8 },
  finishedTitle: { color: tokens.color.text.muted, textDecorationLine: 'line-through' },
  taskTitle: { fontSize: 18, fontWeight: '700', color: tokens.color.text.primary, marginBottom: 6 },
  assignee: { alignSelf: 'flex-start', backgroundColor: tokens.color.surface.inset, color: tokens.color.text.secondary, fontSize: tokens.type['label'], fontWeight: '600', paddingHorizontal: 10, paddingVertical: 5, borderRadius: tokens.radius.pill, overflow: 'hidden' },
  notes: { color: tokens.color.text.muted, lineHeight: 20, marginTop: 8 },
  actionsRow: { flexDirection: 'row', flexWrap: 'wrap', gap: 8, marginTop: 12 },
  actionButton: { backgroundColor: tokens.color.action.primary, borderRadius: tokens.radius.pill, paddingHorizontal: 14, paddingVertical: 8 },
  actionButtonText: { color: tokens.color.text.inverse, fontSize: tokens.type['label'], fontWeight: '700' },
  actionButtonMuted: { backgroundColor: tokens.color.surface.inset, borderRadius: tokens.radius.pill, paddingHorizontal: 14, paddingVertical: 8 },
  actionButtonMutedText: { color: tokens.color.text.secondary, fontSize: tokens.type['label'], fontWeight: '700' },
});
