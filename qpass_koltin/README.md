# QPass SUNMI Kiosk

Native Android kiosk client for the existing QPass Go API. The customer and printer maintenance screens use Jetpack Compose and Material 3. The app uses Retrofit, coroutines, and Room, supports Android API 25 and above, and uses the server for device identity, branch services, ticket numbers, and idempotency.

## Customer workflow

1. Staff activate the device with the provisioned API origin, device ID, and device credential, then set a maintenance PIN.
2. The kiosk authenticates and loads active services for the authorized branch.
3. A customer taps one service. The kiosk writes the request ID to Room before sending it to Go.
4. The returned ticket is saved to Room before the thermal printer is called.
5. Printing problems keep the original ticket and request ID available to staff recovery. Recovery retries that same operation; reprints use the same ticket number.

There is no local queue-number generator or offline ticket issuance.

## Printer and Myanmar text

The app includes `com.sunmi:printerlibrary` and the `InnerPrinterManager` adapter. All printer calls stay behind the adapter. The receipt is rendered as a bitmap with bundled Noto Sans Myanmar under the SIL Open Font License; the license is in `app/src/main/assets/licenses`.

The 58 mm / 384-dot and 80 mm / 576-dot profiles are provisional common widths. Printer command acceptance is reported as submitted, not as proof that paper physically printed or was collected. Confirm K2 MINI firmware compatibility, printable width, Myanmar glyphs, paper-out status, feed, and cutter behavior on the actual unit before production use.

## Kiosk operation

- Device activation and maintenance PIN are encrypted with Android Keystore AES-GCM.
- Local unresolved issue state is stored in Room without destructive migration fallback.
- Network readiness is monitored separately from API reachability. Services refresh periodically while the activity is visible.
- The app enters Lock Task Mode only after an administrator allowlists it. It has a best-effort boot receiver; confirm the SUNMI launcher or device-management policy supports unattended startup.
- English and Myanmar customer copy is in Android string resources; the selected language persists.

For a managed device, an authorized administrator can provision the app as a dedicated-device package. Do not replace existing SUNMI device management without approval from the device owner.

## Build and verification

Install Android SDK Platform 37 and a compatible JDK/Gradle toolchain, then run `gradlew.bat assembleDebug`. Deploy to an API 25 emulator and the physical K2 MINI. Test activation, real Go API service retrieval, duplicate taps, restart recovery, both paper profiles, Myanmar bitmap shaping, paper-out, cutter, full ticket printing, and cashier/TV propagation.

The workspace used for this change has no Android SDK or ADB configured. The Kotlin source and physical printer path therefore remain uncompiled and unverified here. The printer library dependency is not proof of K2 MINI firmware compatibility.

## Production release

Provide the release signing keystore and credentials through a protected local signing configuration or CI secret store. Keep the signing key outside Git. The application ID is `com.shwebank.myapplication`; preserve its signing identity for updates so Room recovery data is not lost through uninstall/reinstall.
