import { useThemeTokens, useThemedStyles } from '@/theme/ThemeProvider';
import type { Tokens } from '@/theme/tokens';
import { Link, useLocalSearchParams, useRouter } from 'expo-router';
import * as ImagePicker from 'expo-image-picker';
import { ChevronLeft, ClipboardCheck, ExternalLink, Square, SquareCheck } from 'lucide-react-native';
import { useEffect, useMemo, useState } from 'react';
import { Image, KeyboardAvoidingView, Linking, Platform, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';

import { createEvent, getEvent, publishEvent, updateEvent, uploadEventImage } from '@/api/staff';
import type { EventDTO } from '@/api/types';
import { useAuth } from '@/auth/AuthContext';
import { safeBack } from '@/navigation/safeBack';
import { isDraftEvent } from '@/events/eventLifecycle';
import { storeSelectedEventID } from '@/staff/selectionStore';
import { Field } from '@/ui/Field';
import { LoadProblem } from '@/ui/LoadProblem';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { SpokenText } from '@/ui/SpokenText';
import {
	createEmptyEventEditForm,
	createEventEditFormFromEvent,
	eventEditImageSelectionFromResult,
	eventEditPreviewText,
	eventEditPublishButtonLabel,
	isEventEditPublishDisabled,
	eventEditPublishHintBody,
	eventEditPublishHintTitle,
	eventEditReadinessWarnings,
	eventEditSaveButtonLabel,
	isEventEditSaveDisabled,
	requireEventEditPayload,
	startMovesBy,
	type EventEditFormState,
} from '@/modules/events/eventEditModel';

export default function EventEditScreen() {
  const tokens = useThemeTokens();
  const styles = useThemedStyles(createStyles);

	const router = useRouter();
	const params = useLocalSearchParams<{ workspaceId?: string; eventId?: string }>();
	const workspaceID = typeof params.workspaceId === 'string' ? params.workspaceId : '';
	const eventID = typeof params.eventId === 'string' ? params.eventId : '';
	const editing = Boolean(eventID);
	const { user, loading: authLoading } = useAuth();
	const [form, setForm] = useState<EventEditFormState>(createEmptyEventEditForm());
	const [event, setEvent] = useState<EventDTO | null>(null);
	const [loading, setLoading] = useState(editing);
	const [saving, setSaving] = useState(false);
	const [publishing, setPublishing] = useState(false);
	const [selectedImage, setSelectedImage] = useState<ImagePicker.ImagePickerAsset | null>(null);
	const [error, setError] = useState<string | null>(null);
	const [notice, setNotice] = useState<string | null>(null);
	const [attempt, setAttempt] = useState(0);

	const targetWorkspaceID = workspaceID || event?.workspaceId || user?.workspaces[0]?.id || '';
	const workspace = user?.workspaces.find((candidate) => candidate.id === targetWorkspaceID) ?? user?.workspaces[0] ?? null;
	const canPublish = isDraftEvent(event?.status);
	const publishWarnings = useMemo(() => eventEditReadinessWarnings(form, event), [form, event]);
	const preview = useMemo(() => eventEditPreviewText(form), [form]);

	useEffect(() => {
		let cancelled = false;
		async function load() {
			// A draft that was just saved here is already on the screen.
			if (!eventID || event?.id === eventID) return;
			setLoading(true);
			setError(null);
			try {
				const loaded = await getEvent(eventID);
				if (!cancelled) {
					setEvent(loaded);
					setForm(createEventEditFormFromEvent(loaded));
					setSelectedImage(null);
				}
			} catch (caught) {
				if (!cancelled) setError(caught instanceof Error ? caught.message : 'Unable to load event');
			} finally {
				if (!cancelled) setLoading(false);
			}
		}
		void load();
		return () => {
			cancelled = true;
		};
	}, [eventID, attempt]);

	function updateField<K extends keyof EventEditFormState>(key: K, value: EventEditFormState[K]) {
		setForm((current) => ({ ...current, [key]: value }));
	}

	async function save() {
		setSaving(true);
		setError(null);
		setNotice(null);
		try {
			const payload = requireEventEditPayload(form);
			let saved = editing ? await updateEvent(eventID, payload) : await createEvent(targetWorkspaceID, payload);
			let pictureProblem: string | null = null;
			if (selectedImage) {
				try {
					saved = await uploadEventImage(saved.id, selectedImage);
					setSelectedImage(null);
				} catch (caught) {
					pictureProblem = caught instanceof Error ? caught.message : 'unknown error';
				}
			}
			setEvent(saved);
			setForm({ ...createEventEditFormFromEvent(saved), ...(pictureProblem ? { imageUrl: form.imageUrl } : {}) });
			await storeSelectedEventID(saved.id);
			if (pictureProblem) setError(`The event is saved, but its picture is not: ${pictureProblem}. Save again to try once more, or remove the picture.`);
			else setNotice(editing ? 'Event updated.' : 'Draft event created.');
			// Not a new route: that starts this screen again, without the picture and the messages.
			if (!editing) router.setParams({ eventId: saved.id, workspaceId: saved.workspaceId });
			return pictureProblem ? null : saved;
		} catch (caught) {
			setError(caught instanceof Error ? caught.message : 'Unable to save event');
			return null;
		} finally {
			setSaving(false);
		}
	}

	async function chooseImage() {
		setError(null);
		const result = await ImagePicker.launchImageLibraryAsync({
			mediaTypes: ['images'],
			allowsEditing: true,
			aspect: [16, 9],
			quality: 0.9,
		});
		const selection = eventEditImageSelectionFromResult(result);
		if (selection) {
			setSelectedImage(selection.selectedImage);
			updateField('imageUrl', selection.imageUrl);
			setNotice(selection.notice);
		}
	}

	async function saveAndPublish() {
		const saved = await save();
		if (!saved) return;
		setPublishing(true);
		setError(null);
		try {
			const published = await publishEvent(saved.id);
			setEvent(published);
			setForm(createEventEditFormFromEvent(published));
			setNotice('Event published.');
		} catch (caught) {
			setError(caught instanceof Error ? caught.message : 'Unable to publish event');
		} finally {
			setPublishing(false);
		}
	}

	if (authLoading) return <CenteredState title="Checking session…" />;
	if (!user) return <CenteredState title="Sign in required" body="Organizer tools require a workspace account." />;
	if (!workspace) return <CenteredState title="No workspace found" body="Create or join a workspace before creating events." />;
	if (!editing && !targetWorkspaceID) return <CenteredState title="Missing workspace" body="Open event creation from Staff mode." />;

	const header = (
		<View style={styles.header}>
			<Pressable accessibilityRole="button" accessibilityLabel="Back" onPress={() => safeBack('/staff')} style={styles.backButton}>
				<ChevronLeft size={24} color={tokens.color.text.primary} />
			</Pressable>
			<View style={styles.headerCopy}>
				<Text style={styles.kicker}>{editing ? 'Edit event' : 'Create event'}</Text>
				<Text style={styles.title}>{editing ? 'Event setup' : 'New event'}</Text>
				<Text style={styles.subtitle}>{workspace.name}</Text>
			</View>
		</View>
	);
	// An empty form would save over the show that did not load.
	if (editing && event?.id !== eventID) {
		return (
			<View style={styles.screen}>
				{header}
				<View style={styles.content}>
					{loading ? <Text style={styles.message}>Loading event…</Text> : <LoadProblem error={error} loadedAt={null} onRetry={() => setAttempt(attempt + 1)} />}
				</View>
			</View>
		);
	}

	return (
		<KeyboardAvoidingView style={styles.screen} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
			{header}

			<ScrollView contentContainerStyle={styles.content} keyboardShouldPersistTaps="handled">
				{error ? <SpokenText style={styles.error}>{error}</SpokenText> : null}
				{notice ? <SpokenText style={styles.notice}>{notice}</SpokenText> : null}

				{event ? (
					<View style={styles.linkRow}>
						<Link href={{ pathname: '/readiness', params: { eventId: event.id } }} style={styles.linkPill}>
							<View style={styles.linkPillInner}><ClipboardCheck size={15} color={tokens.color.status.info} /><Text style={styles.linkPillText}>Readiness</Text></View>
						</Link>
						{event.publicSlug ? <Link href={{ pathname: '/event-detail', params: { slug: event.publicSlug } }} style={styles.linkPill}>Mobile preview</Link> : null}
						{event.publicUrl ? (
							<Pressable accessibilityRole="link" onPress={() => void Linking.openURL(event.publicUrl!)} style={styles.linkPillButton}>
								<ExternalLink size={15} color={tokens.color.status.info} /><Text style={styles.linkPillText}>Web preview</Text>
							</Pressable>
						) : null}
					</View>
				) : null}

				<View style={styles.panel}>
					<Text style={styles.sectionTitle}>Public basics</Text>
					<Field label="Title" value={form.title} onChangeText={(value) => updateField('title', value)} placeholder="Warehouse Frequencies" />
					<Field label="Starts at" value={form.startsAt} onChangeText={(value) => updateField('startsAt', value)} placeholder="2026-06-19 21:00" />
					<Text style={styles.previewText}>{form.timeZone ? `The start is in the time zone ${form.timeZone.replaceAll('_', ' ')}. ${event ? 'You can change that on the website.' : 'You can change that on the website after you save.'}` : 'The start is in the time zone of this phone. Choose the zone where the show happens on the website.'}</Text>
					{startMovesBy(form) ? (
						<Pressable accessibilityRole="checkbox" aria-checked={form.moveShifts} onPress={() => updateField('moveShifts', !form.moveShifts)} style={styles.checkRow}>
							{form.moveShifts ? <SquareCheck size={22} color={tokens.color.text.primary} /> : <Square size={22} color={tokens.color.text.primary} />}
							<Text style={styles.checkText}>Move open shifts and tasks by the same amount of time. The people on them get an email about the new time.</Text>
						</Pressable>
					) : null}
					<Field label="Location" value={form.locationDisplay} onChangeText={(value) => updateField('locationDisplay', value)} placeholder="Pilsen, Chicago" />
					<View style={styles.imagePickerBlock}>
						{form.imageUrl ? <Image source={{ uri: form.imageUrl }} style={styles.imagePreview} resizeMode="cover" /> : <View style={styles.imagePlaceholder}><Text style={styles.imagePlaceholderText}>No hero image</Text></View>}
						{!event || event.canUploadImage ? <PrimaryButton onPress={() => void chooseImage()} style={styles.imageButton} label={form.imageUrl ? 'Choose different image' : 'Choose image'} /> : null}
						{form.imageUrl ? <PrimaryButton variant="secondary" onPress={() => { setSelectedImage(null); updateField('imageUrl', ''); }} style={styles.imageButton} label="Remove image" /> : null}
					</View>
					<Field label="Description" value={form.publicDescription} onChangeText={(value) => updateField('publicDescription', value)} placeholder="What should attendees know?" multiline />
				</View>

				<View style={styles.panel}>
					<Text style={styles.sectionTitle}>Tickets</Text>
					<Field label="Capacity" value={form.ticketAllocation} onChangeText={(value) => updateField('ticketAllocation', value.replace(/[^0-9]/g, ''))} keyboardType="number-pad" />
					<View style={styles.segmentRow}>
						<SegmentButton label="Free" selected={form.pricingMode === 'free'} onPress={() => updateField('pricingMode', 'free')} />
						<SegmentButton label="Fixed price" selected={form.pricingMode === 'fixed'} onPress={() => updateField('pricingMode', 'fixed')} />
					</View>
					{form.pricingMode === 'fixed' ? (
						<Field label="Ticket price" value={form.ticketPriceDollars} onChangeText={(value) => updateField('ticketPriceDollars', value)} keyboardType="decimal-pad" placeholder="18.00" />
					) : null}
					<Text style={styles.previewText}>{preview}</Text>
				</View>

				<View style={styles.actionBar}>
					<View style={styles.publishHint}>
						<Text style={styles.publishHintTitle}>{eventEditPublishHintTitle(publishWarnings)}</Text>
						{eventEditPublishHintBody(publishWarnings).map((body) => <Text key={body} style={styles.publishHintBody}>{body}</Text>)}
					</View>
					<PrimaryButton onPress={() => void save()} disabled={isEventEditSaveDisabled(saving, publishing)} busy={saving} label={eventEditSaveButtonLabel(saving)} />
					<PrimaryButton variant="secondary" onPress={() => void saveAndPublish()} disabled={isEventEditPublishDisabled(editing, canPublish, saving, publishing)} busy={publishing} label={eventEditPublishButtonLabel(editing, canPublish, publishing)} />
				</View>
			</ScrollView>
		</KeyboardAvoidingView>
	);
}

function SegmentButton({ label, selected, onPress }: { label: string; selected: boolean; onPress: () => void }) {

  const styles = useThemedStyles(createStyles);

	return (
		<Pressable accessibilityRole="radio" aria-checked={selected} onPress={onPress} style={[styles.segmentButton, selected && styles.segmentButtonActive]}>
			<Text style={[styles.segmentButtonText, selected && styles.segmentButtonTextActive]}>{label}</Text>
		</Pressable>
	);
}

function CenteredState({ title, body }: { title: string; body?: string }) {

  const styles = useThemedStyles(createStyles);

	return (
		<View style={styles.centered}>
			<Text style={styles.centeredTitle}>{title}</Text>
			{body ? <Text style={styles.centeredBody}>{body}</Text> : null}
		</View>
	);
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
	linkRow: { flexDirection: 'row', flexWrap: 'wrap', gap: 10 },
	linkPill: { backgroundColor: tokens.color.statusSurface.info, color: tokens.color.status.info, borderRadius: tokens.radius.pill, overflow: 'hidden', paddingHorizontal: 14, paddingVertical: 10, fontWeight: '700' },
	linkPillInner: { flexDirection: 'row', alignItems: 'center', gap: 6 },
	linkPillButton: { flexDirection: 'row', alignItems: 'center', gap: 6, backgroundColor: tokens.color.statusSurface.info, borderRadius: tokens.radius.pill, paddingHorizontal: 14, paddingVertical: 10 },
	linkPillText: { color: tokens.color.text.primary, fontWeight: '700' },
	panel: { backgroundColor: tokens.color.surface.inset, borderRadius: tokens.radius.panel, padding: 20, gap: 14 },
	sectionTitle: { color: tokens.color.text.primary, fontSize: 20, fontWeight: '700' },
	imagePickerBlock: { gap: 10 },
	imagePreview: { width: '100%', height: 180, borderRadius: 20, backgroundColor: tokens.color.border.subtle },
	imagePlaceholder: { width: '100%', height: 180, borderRadius: 20, backgroundColor: tokens.color.surface.inset, alignItems: 'center', justifyContent: 'center' },
	imagePlaceholderText: { color: tokens.color.text.muted, fontWeight: '700' },
	imageButton: { alignSelf: 'flex-start' },
	segmentRow: { flexDirection: 'row', gap: 10 },
	segmentButton: { flex: 1, borderRadius: tokens.radius.control, backgroundColor: tokens.color.surface.panel, borderWidth: 1, borderColor: tokens.color.border.subtle, paddingVertical: 14, alignItems: 'center' },
	segmentButtonActive: { backgroundColor: tokens.color.action.primary, borderColor: tokens.color.text.primary },
	segmentButtonText: { color: tokens.color.text.primary, fontWeight: '700' },
	segmentButtonTextActive: { color: tokens.color.text.inverse },
	checkRow: { flexDirection: 'row', alignItems: 'flex-start', gap: 12, minHeight: 44 },
	checkText: { flex: 1, color: tokens.color.text.primary, lineHeight: 20 },
	previewText: { color: tokens.color.text.secondary, fontWeight: '700', lineHeight: 20 },
	actionBar: { gap: 12 },
	publishHint: { backgroundColor: tokens.color.surface.inset, borderRadius: 18, padding: 16, gap: 5 },
	publishHintTitle: { color: tokens.color.text.primary, fontWeight: '700' },
	publishHintBody: { color: tokens.color.text.muted, fontWeight: '700', lineHeight: 20 },
	message: { color: tokens.color.text.muted, fontWeight: '700' },
	error: { color: tokens.color.status.danger, fontWeight: '700', lineHeight: 20 },
	notice: { color: tokens.color.status.success, fontWeight: '700', lineHeight: 20 },
	centered: { flex: 1, alignItems: 'center', justifyContent: 'center', backgroundColor: tokens.color.surface.panel, padding: 24 },
	centeredTitle: { color: tokens.color.text.primary, fontSize: 24, fontWeight: '700', textAlign: 'center' },
	centeredBody: { color: tokens.color.text.muted, textAlign: 'center', marginTop: 8, lineHeight: 21 },
});
