import { useThemeTokens, useThemedStyles } from '@/theme/ThemeProvider';
import type { Tokens } from '@/theme/tokens';
import { CameraView, useCameraPermissions, type BarcodeScanningResult } from 'expo-camera';
import { router, useLocalSearchParams } from 'expo-router';
import { ChevronDown, CircleHelp, ShieldCheck, ShieldX, TriangleAlert, Zap } from 'lucide-react-native';
import { useRef, useState } from 'react';
import { ImageBackground, Pressable, StyleSheet, Text, TextInput, View } from 'react-native';

import { checkInTicket } from '@/api/door';
import { scanFailure, scanResult, stillInView, type ScanResult } from '@/modules/door/scanResult';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { useSpoken } from '@/ui/SpokenText';

const icons = { admitted: ShieldCheck, used: TriangleAlert, refused: ShieldX, unchecked: CircleHelp };
// Dark enough for white text, and the same in both themes, like the rest of the scanner.
const colors = { admitted: '#006b2c', used: '#854a00', refused: '#b42332', unchecked: '#3d3846' };

export default function ScannerScreen() {
  const tokens = useThemeTokens();
  const styles = useThemedStyles(createStyles);

  const params = useLocalSearchParams<{ eventId?: string }>();
  const eventID = typeof params.eventId === 'string' ? params.eventId : '';
  const [code, setCode] = useState('');
  const [result, setResult] = useState<ScanResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [torch, setTorch] = useState(false);
  const [permission, requestPermission] = useCameraPermissions();
  // The camera reports a code many times a second, sooner than the screen can change. So this
  // is closed at once, and stays closed until the next guest.
  const busy = useRef(false);
  const checked = useRef({ code: '', seenAt: 0 });

  function handleBarcodeScanned({ data }: BarcodeScanningResult) {
    if (stillInView(checked.current, data, Date.now())) checked.current.seenAt = Date.now();
    else void checkIn(data);
  }

  async function checkIn(entered: string) {
    const trimmed = entered.trim();
    if (busy.current || !eventID || !trimmed) return;
    busy.current = true;
    checked.current = { code: entered, seenAt: Date.now() };
    setLoading(true);
    setCode(trimmed);
    try {
      setResult(scanResult(await checkInTicket(eventID, trimmed)));
    } catch (caught) {
      setResult(scanFailure(caught));
    } finally {
      setLoading(false);
    }
  }

  function nextGuest() {
    busy.current = false;
    setResult(null);
    setCode('');
  }

  function tryAgain() {
    busy.current = false;
    setResult(null);
    void checkIn(code);
  }

  const ResultIcon = result ? icons[result.kind] : null;
  useSpoken(result ? `${result.title}. ${result.detail}` : null);

  return (
    <View style={styles.screen}>
      <ImageBackground
        source={{ uri: 'https://images.unsplash.com/photo-1571204829887-3b8d69e4094d?auto=format&fit=crop&w=1080&q=80' }}
        style={styles.background}
        imageStyle={styles.backgroundImage}
      />
      <View style={styles.topBar}>
        <Pressable accessibilityRole="button" accessibilityLabel="Back to staff" onPress={() => router.replace('/staff')} style={styles.roundButton}>
          <ChevronDown size={24} color={tokens.color.text.onImmersive} />
        </Pressable>
        <Text style={styles.scannerPill}>SCANNER</Text>
        <Pressable accessibilityRole="switch" accessibilityLabel="Light" aria-checked={torch} onPress={() => setTorch(!torch)} style={[styles.roundButton, torch && styles.roundButtonOn]}>
          <Zap size={20} color={torch ? '#000000' : tokens.color.text.onImmersive} />
        </Pressable>
      </View>

      <View style={styles.center}>
        <View style={styles.viewfinder}>
          {permission?.granted ? (
            <CameraView
              style={styles.camera}
              facing="back"
              enableTorch={torch}
              barcodeScannerSettings={{ barcodeTypes: ['qr'] }}
              onBarcodeScanned={handleBarcodeScanned}
            />
          ) : (
            <View style={styles.permissionPanel}>
              <Text style={styles.permissionTitle}>Camera access</Text>
              <Text style={styles.permissionText}>Allow camera access to scan ticket QR codes.</Text>
              <Pressable accessibilityRole="button" onPress={requestPermission} style={styles.permissionButton}>
                <Text style={styles.permissionButtonText}>Enable camera</Text>
              </Pressable>
            </View>
          )}
          <View style={[styles.corner, styles.topLeft]} />
          <View style={[styles.corner, styles.topRight]} />
          <View style={[styles.corner, styles.bottomLeft]} />
          <View style={[styles.corner, styles.bottomRight]} />
          {result && ResultIcon ? (
            <View accessibilityRole="alert" accessibilityLiveRegion="assertive" style={[styles.resultOverlay, { backgroundColor: colors[result.kind] }]}>
              <ResultIcon size={64} color={tokens.color.text.onImmersive} />
              <Text style={styles.resultTitle}>{result.title}</Text>
              <Text style={styles.resultDetail}>{result.detail}</Text>
            </View>
          ) : <View style={styles.scanLine} />}
        </View>
      </View>

      <View style={styles.footer}>
        {result ? (
          <>
            {result.kind === 'unchecked' ? <PrimaryButton variant="secondary" onPress={tryAgain} label="Try again" /> : null}
            <PrimaryButton onPress={nextGuest} label="Next guest" />
          </>
        ) : (
          <>
            <TextInput
              value={code}
              onChangeText={setCode}
              accessibilityLabel="Ticket code"
              placeholder="Ticket code"
              placeholderTextColor="rgba(255,255,255,0.7)"
              autoCapitalize="none"
              autoCorrect={false}
              editable={!loading}
              style={styles.input}
              onSubmitEditing={() => void checkIn(code)}
            />
            <PrimaryButton disabled={!eventID || !code.trim()} busy={loading} onPress={() => void checkIn(code)} label={loading ? 'Checking in…' : 'Check in'} />
            <Text style={styles.footerText}>{eventID ? 'Point the camera at a QR code, or type the ticket code.' : 'Choose an event under Staff first, then open the scanner from there.'}</Text>
          </>
        )}
      </View>
    </View>
  );
}

const createStyles = (tokens: Tokens) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: tokens.color.surface.immersive, position: 'relative' },
  background: { position: 'absolute', top: 0, right: 0, bottom: 0, left: 0, opacity: 0.4 },
  backgroundImage: { resizeMode: 'cover' },
  topBar: { position: 'absolute', top: 48, left: 0, right: 0, paddingHorizontal: 16, zIndex: 20, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  roundButton: { width: 40, height: 40, borderRadius: 20, backgroundColor: 'rgba(255,255,255,0.20)', alignItems: 'center', justifyContent: 'center' },
  roundButtonOn: { backgroundColor: tokens.color.text.onImmersive },
  scannerPill: { color: tokens.color.text.onImmersive, backgroundColor: 'rgba(255,255,255,0.20)', paddingHorizontal: 16, paddingVertical: 7, borderRadius: tokens.radius.pill, overflow: 'hidden', fontSize: 14, fontWeight: '700', letterSpacing: 1.4 },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 32, zIndex: 10 },
  viewfinder: { width: '100%', aspectRatio: 1, borderWidth: 2, borderColor: 'rgba(255,255,255,0.30)', borderRadius: 40, position: 'relative' },
  camera: { position: 'absolute', top: 0, right: 0, bottom: 0, left: 0, borderRadius: 38, overflow: 'hidden' },
  permissionPanel: { position: 'absolute', top: 0, right: 0, bottom: 0, left: 0, borderRadius: 38, backgroundColor: 'rgba(0,0,0,0.45)', alignItems: 'center', justifyContent: 'center', padding: 22 },
  permissionTitle: { color: tokens.color.text.onImmersive, fontSize: 22, fontWeight: '700', marginBottom: 8 },
  permissionText: { color: 'rgba(255,255,255,0.78)', textAlign: 'center', lineHeight: 20, marginBottom: 16 },
  permissionButton: { backgroundColor: tokens.color.surface.panel, borderRadius: tokens.radius.pill, paddingHorizontal: 18, paddingVertical: 10 },
  permissionButtonText: { color: tokens.color.text.primary, fontWeight: '700' },
  corner: { position: 'absolute', width: 48, height: 48, borderColor: tokens.color.surface.panel },
  topLeft: { top: -4, left: -4, borderTopWidth: 4, borderLeftWidth: 4, borderTopLeftRadius: 40 },
  topRight: { top: -4, right: -4, borderTopWidth: 4, borderRightWidth: 4, borderTopRightRadius: 40 },
  bottomLeft: { bottom: -4, left: -4, borderBottomWidth: 4, borderLeftWidth: 4, borderBottomLeftRadius: 40 },
  bottomRight: { bottom: -4, right: -4, borderBottomWidth: 4, borderRightWidth: 4, borderBottomRightRadius: 40 },
  scanLine: { position: 'absolute', left: '5%', right: '5%', top: '50%', height: 2, backgroundColor: tokens.color.status.success, borderRadius: tokens.radius.pill },
  resultOverlay: { position: 'absolute', top: 0, right: 0, bottom: 0, left: 0, borderRadius: 38, alignItems: 'center', justifyContent: 'center', gap: 10, padding: 22 },
  resultTitle: { color: tokens.color.text.onImmersive, fontSize: 28, fontWeight: '700', textAlign: 'center' },
  resultDetail: { color: tokens.color.text.onImmersive, fontSize: 16, lineHeight: 22, fontWeight: '600', textAlign: 'center' },
  footer: { gap: 12, padding: 32, paddingBottom: 48, zIndex: 10 },
  input: { minHeight: 54, borderRadius: 18, backgroundColor: 'rgba(255,255,255,0.18)', color: tokens.color.text.onImmersive, paddingHorizontal: 16, fontWeight: '700', letterSpacing: 1.5 },
  footerText: { textAlign: 'center', color: 'rgba(255,255,255,0.70)', fontSize: 14, fontWeight: '600' },
});
