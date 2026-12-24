import { useThemeTokens, useThemedStyles } from '@/theme/ThemeProvider';
import type { Tokens } from '@/theme/tokens';
import { useLocalSearchParams } from 'expo-router';
import { ChevronLeft, Plus, Users, X } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';

import { createEventRole, getEvent, listEventRoleApplications, listEventRoles, reviewEventRoleApplication, updateEventRole } from '@/api/staff';
import type { EventRoleApplicationDTO, EventRoleApplicationStatus, EventRoleDTO } from '@/api/types';
import { useAuth } from '@/auth/AuthContext';
import { canManageCrew, workspaceOfEvent } from '@/modules/staff/staffOperatorModel';
import { safeBack } from '@/navigation/safeBack';
import { useScreenData } from '@/navigation/useScreenData';
import { ConfirmAction } from '@/ui/ConfirmAction';
import { Field } from '@/ui/Field';
import { LoadProblem } from '@/ui/LoadProblem';
import { Pill } from '@/ui/Pill';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { SpokenText } from '@/ui/SpokenText';

// The applicant gets an email about the ones with an answer.
const reviewActions: { label: string; status: EventRoleApplicationStatus; answer?: string }[] = [
  { label: 'Review', status: 'under_review' },
  { label: 'Accept', status: 'accepted', answer: 'was accepted' },
  { label: 'Waitlist', status: 'waitlisted', answer: 'is on the waitlist' },
  { label: 'Reject', status: 'rejected', answer: 'was rejected' },
  { label: 'Confirm', status: 'confirmed' },
];

export default function RolesScreen() {
  const tokens = useThemeTokens();
  const styles = useThemedStyles(createStyles);

  const params = useLocalSearchParams<{ eventId?: string }>();
  const eventID = typeof params.eventId === 'string' ? params.eventId : '';
  const { user } = useAuth();
  const { data, loadedAt, loading, error: loadError, reload, change } = useScreenData(eventID, async () => {
    const [event, roles, applications] = await Promise.all([getEvent(eventID), listEventRoles(eventID), listEventRoleApplications(eventID)]);
    return { event, roles, applications };
  });
  const roles = data?.roles ?? [];
  const applications = data?.applications ?? [];
  const canManage = canManageCrew(workspaceOfEvent(user?.workspaces, data?.event ?? null));
  const [error, setError] = useState<string | null>(eventID ? null : 'Missing event ID. Open Roles from Staff mode.');
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [capacity, setCapacity] = useState('1');
  const [isPublic, setIsPublic] = useState(true);
  const [isActive, setIsActive] = useState(true);
  const [editingRoleID, setEditingRoleID] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [updatingID, setUpdatingID] = useState<string | null>(null);
  const [asking, setAsking] = useState<{ applicationID: string; status: EventRoleApplicationStatus } | null>(null);

  async function saveRole() {
    const trimmedName = name.trim();
    const nextCapacity = Number.parseInt(capacity, 10);
    if (!trimmedName) {
      setError('Role name is required.');
      return;
    }
    if (Number.isNaN(nextCapacity) || nextCapacity < 0) {
      setError('Capacity must be zero or greater.');
      return;
    }
    setCreating(true);
    setError(null);
    try {
      if (editingRoleID) {
        const updated = await updateEventRole(eventID, editingRoleID, { name: trimmedName, description: description.trim(), capacity: nextCapacity, public: isPublic, active: isActive });
        change((current) => ({ ...current, roles: current.roles.map((role) => (role.id === updated.id ? updated : role)) }));
        stopEditingRole();
      } else {
        const created = await createEventRole(eventID, { name: trimmedName, description: description.trim(), capacity: nextCapacity, public: isPublic });
        change((current) => ({ ...current, roles: [created, ...current.roles.filter((role) => role.id !== created.id)] }));
        resetRoleForm();
      }
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to save role');
    } finally {
      setCreating(false);
    }
  }

  function startEditingRole(role: EventRoleDTO) {
    setEditingRoleID(role.id);
    setName(role.name);
    setDescription(role.description);
    setCapacity(String(role.capacity));
    setIsPublic(role.public);
    setIsActive(role.active);
    setError(null);
  }

  function stopEditingRole() {
    setEditingRoleID(null);
    resetRoleForm();
  }

  function resetRoleForm() {
    setName('');
    setDescription('');
    setCapacity('1');
    setIsPublic(true);
    setIsActive(true);
  }

  async function review(application: EventRoleApplicationDTO, status: EventRoleApplicationStatus) {
    if (updatingID) return;
    setUpdatingID(application.id);
    setError(null);
    try {
      const updated = await reviewEventRoleApplication(eventID, application.id, status);
      change((current) => ({ ...current, applications: current.applications.map((candidate) => (candidate.id === updated.id ? updated : candidate)) }));
      setAsking(null);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Unable to update application');
    } finally {
      setUpdatingID(null);
    }
  }

  function roleName(roleID: string) {
    return roles.find((role) => role.id === roleID)?.name ?? 'Role';
  }

  return (
    <View style={styles.screen}>
      <View style={styles.header}>
        <Pressable accessibilityRole="button" accessibilityLabel="Back" onPress={() => safeBack('/staff')} style={styles.backButton}>
          <ChevronLeft size={24} color={tokens.color.text.primary} />
        </Pressable>
        <View>
          <Text style={styles.kicker}>Crew</Text>
          <Text style={styles.title}>Roles</Text>
        </View>
      </View>

      <ScrollView contentContainerStyle={styles.content} keyboardShouldPersistTaps="handled">
        {loading ? <Text style={styles.message}>Loading roles…</Text> : null}
        <LoadProblem error={loadError} loadedAt={loadedAt} onRetry={reload} />
        {error ? <SpokenText style={styles.error}>{error}</SpokenText> : null}
        {data && !canManage ? <Text style={styles.message}>Only an owner of the workspace can change roles and answer applications.</Text> : null}

        {canManage ? (
          <View style={styles.panel}>
            <View style={styles.panelHeaderRow}>
              <Text style={styles.panelTitle}>{editingRoleID ? 'Edit role' : 'Create role'}</Text>
              {editingRoleID ? (
                <Pressable accessibilityRole="button" accessibilityLabel="Stop editing" onPress={stopEditingRole} style={styles.cancelEditButton}><X size={16} color={tokens.color.text.muted} /></Pressable>
              ) : null}
            </View>
            <Field value={name} onChangeText={setName} placeholder="Door volunteer, performer, vendor…" />
            <Field value={capacity} onChangeText={(value) => setCapacity(value.replace(/[^0-9]/g, ''))} placeholder="Capacity" keyboardType="number-pad" />
            <View style={styles.visibilityRow}>
              <VisibilityButton label="Public" selected={isPublic} onPress={() => setIsPublic(true)} />
              <VisibilityButton label="Private" selected={!isPublic} onPress={() => setIsPublic(false)} />
            </View>
            <Text style={styles.helpText}>{isPublic ? 'Public roles can appear on the attendee-facing event page.' : 'Private roles stay internal for organizer planning.'}</Text>
            {editingRoleID ? (
              <>
                <View style={styles.visibilityRow}>
                  <VisibilityButton label="Active" selected={isActive} onPress={() => setIsActive(true)} />
                  <VisibilityButton label="Inactive" selected={!isActive} onPress={() => setIsActive(false)} />
                </View>
                <Text style={styles.helpText}>{isActive ? 'Active roles can receive applications if public.' : 'Inactive roles stay in organizer history but are hidden from public application flow.'}</Text>
              </>
            ) : null}
            <Field value={description} onChangeText={setDescription} placeholder="What should applicants know?" multiline style={styles.textArea} />
            <PrimaryButton busy={creating} onPress={() => void saveRole()} icon={<Plus size={18} color={tokens.color.text.inverse} />} label={creating ? 'Saving…' : editingRoleID ? 'Save role' : 'Create role'} />
          </View>
        ) : null}

        <View style={styles.section}>
          <Text style={styles.sectionTitle}>Open roles</Text>
          {data && roles.length === 0 ? <Text style={styles.message}>No roles yet.</Text> : null}
          {roles.map((role) => (
            <View key={role.id} style={styles.roleCard}>
              <View style={styles.roleIcon}><Users size={18} color={tokens.color.text.primary} /></View>
              <View style={styles.roleCopy}>
                <Text style={styles.roleName}>{role.name}</Text>
                <Text style={styles.roleMeta}>{role.capacity > 0 ? `${role.capacity} spots` : 'No limit'} · {role.public ? 'public' : 'private'} · {role.active ? 'active' : 'inactive'}</Text>
                {role.description ? <Text style={styles.roleDescription}>{role.description}</Text> : null}
                {canManage ? <PrimaryButton variant="secondary" onPress={() => startEditingRole(role)} style={styles.editRoleButton} label="Edit role" accessibilityLabel={`Edit role ${role.name}`} /> : null}
              </View>
            </View>
          ))}
        </View>

        <View style={styles.section}>
          <Text style={styles.sectionTitle}>Applications</Text>
          {data && applications.length === 0 ? <Text style={styles.message}>No applications yet.</Text> : null}
          {applications.map((application) => {
            const asked = asking?.applicationID === application.id ? reviewActions.find((action) => action.status === asking.status) : undefined;
            return (
              <View key={application.id} style={styles.applicationCard}>
                <View style={styles.applicationHeader}>
                  <View style={styles.applicantCopy}>
                    <Text style={styles.applicantName}>{application.applicantName}</Text>
                    <Text style={styles.roleMeta}>{roleName(application.roleId)} · {application.applicantEmail}</Text>
                  </View>
                  <Pill tone="info">{application.status.replaceAll('_', ' ')}</Pill>
                </View>
                {application.message ? <Text style={styles.applicationMessage}>{application.message}</Text> : null}
                {canManage ? (
                  <View style={styles.actionsRow}>
                    {reviewActions.map((action) => (
                      <PrimaryButton key={action.status} variant="secondary" disabled={updatingID === application.id || application.status === action.status} onPress={() => (action.answer ? setAsking({ applicationID: application.id, status: action.status }) : void review(application, action.status))} label={updatingID === application.id ? 'Saving…' : action.label} accessibilityLabel={`${action.label} ${application.applicantName}`} />
                    ))}
                  </View>
                ) : null}
                {canManage && asked && asked.status !== application.status ? (
                  <ConfirmAction question={`Email ${application.applicantName} (${application.applicantEmail}) that their application ${asked.answer}?`} action={asked.label} keep="Not now" busy={updatingID === application.id} onConfirm={() => void review(application, asked.status)} onKeep={() => setAsking(null)} />
                ) : null}
              </View>
            );
          })}
        </View>
      </ScrollView>
    </View>
  );
}

function VisibilityButton({ label, selected, onPress }: { label: string; selected: boolean; onPress: () => void }) {

  const styles = useThemedStyles(createStyles);

  return (
    <Pressable accessibilityRole="radio" aria-checked={selected} onPress={onPress} style={[styles.visibilityButton, selected && styles.visibilityButtonActive]}>
      <Text style={[styles.visibilityButtonText, selected && styles.visibilityButtonTextActive]}>{label}</Text>
    </Pressable>
  );
}

const createStyles = (tokens: Tokens) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: tokens.color.surface.panel, padding: 24, paddingTop: 56 },
  header: { flexDirection: 'row', alignItems: 'center', gap: 16, marginBottom: 24 },
  backButton: { width: 40, height: 40, borderRadius: 20, backgroundColor: tokens.color.surface.inset, alignItems: 'center', justifyContent: 'center' },
  kicker: { alignSelf: 'flex-start', color: tokens.color.text.muted, backgroundColor: tokens.color.surface.inset, paddingHorizontal: 8, paddingVertical: 4, borderRadius: tokens.radius.pill, overflow: 'hidden', textTransform: 'uppercase', letterSpacing: 1.5, fontSize: tokens.type['label'], fontWeight: '700' },
  title: { fontSize: tokens.type['title'], fontWeight: '700', letterSpacing: -1, color: tokens.color.text.primary, marginTop: 6 },
  content: { gap: 22, paddingBottom: 48 },
  panel: { backgroundColor: tokens.color.surface.inset, borderRadius: tokens.radius.panel, padding: 18, gap: 12 },
  panelHeaderRow: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 12 },
  panelTitle: { color: tokens.color.text.primary, fontSize: 20, fontWeight: '700' },
  cancelEditButton: { width: 32, height: 32, borderRadius: tokens.radius.control, backgroundColor: tokens.color.surface.panel, alignItems: 'center', justifyContent: 'center' },
  textArea: { minHeight: 104 },
  visibilityRow: { flexDirection: 'row', gap: 10 },
  visibilityButton: { flex: 1, borderRadius: tokens.radius.control, borderWidth: 1, borderColor: tokens.color.border.subtle, backgroundColor: tokens.color.surface.panel, paddingVertical: 13, alignItems: 'center' },
  visibilityButtonActive: { backgroundColor: tokens.color.action.primary, borderColor: tokens.color.text.primary },
  visibilityButtonText: { color: tokens.color.text.primary, fontWeight: '700' },
  visibilityButtonTextActive: { color: tokens.color.text.inverse },
  helpText: { color: tokens.color.text.muted, fontSize: tokens.type['label'], lineHeight: 18, fontWeight: '600' },
  section: { gap: 12 },
  sectionTitle: { color: tokens.color.text.primary, fontSize: 20, fontWeight: '700' },
  message: { color: tokens.color.text.muted, fontWeight: '700', lineHeight: 20 },
  error: { color: tokens.color.status.danger, fontWeight: '700', lineHeight: 20 },
  roleCard: { backgroundColor: tokens.color.surface.panel, borderRadius: 22, borderWidth: 1, borderColor: tokens.color.surface.inset, padding: 16, flexDirection: 'row', gap: 14 },
  roleIcon: { width: 40, height: 40, borderRadius: 20, backgroundColor: tokens.color.surface.inset, alignItems: 'center', justifyContent: 'center' },
  roleCopy: { flex: 1 },
  roleName: { color: tokens.color.text.primary, fontSize: 18, fontWeight: '700' },
  roleMeta: { color: tokens.color.text.muted, fontSize: tokens.type['label'], fontWeight: '700', marginTop: 3 },
  roleDescription: { color: tokens.color.text.secondary, lineHeight: 20, marginTop: 8 },
  editRoleButton: { alignSelf: 'flex-start', marginTop: 10 },
  applicationCard: { backgroundColor: tokens.color.surface.inset, borderRadius: 22, padding: 16, gap: 12 },
  applicationHeader: { flexDirection: 'row', justifyContent: 'space-between', gap: 12 },
  applicantCopy: { flex: 1 },
  applicantName: { color: tokens.color.text.primary, fontSize: 18, fontWeight: '700' },
  applicationMessage: { color: tokens.color.text.secondary, lineHeight: 20 },
  actionsRow: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
});
