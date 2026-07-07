import { appEnvironmentConfig } from '@sneat/app';
import { IEnvironmentConfig } from '@sneat/core';

// Single environment for contactus — fail-safe by construction.
// appEnvironmentConfig returns this production config on every deployed domain
// and the Firebase emulator config only on localhost (decided at runtime from
// the hostname). No environment.prod.ts / fileReplacements: a mis-built or
// mis-deployed bundle can never point real users at the emulator.
//
// Reuses the shared sneat production Firebase project (sneat-eur3-1) — contactus
// shares auth, spaces and Firestore with the rest of the sneat ecosystem.
export const contactusAppEnvironmentConfig: IEnvironmentConfig =
  appEnvironmentConfig({
    production: true,
    agents: {},
    firebaseConfig: {
      projectId: 'sneat-eur3-1',
      appId: '1:588648831063:web:303af7e0c5f8a7b10d6b12',
      apiKey: 'AIzaSyCeQu1WC182yD0VHrRm4nHUxVf27fY-MLQ',
      // authDomain intentionally omitted: appEnvironmentConfig defaults it to the
      // current origin, so sign-in stays same-origin whether the app is served at
      // contactus.app, contactus-app.web.app, or a preview channel.
      messagingSenderId: '588648831063',
      measurementId: 'G-TYBDTV738R',
    },
    // Full-page redirect sign-in is the robust default for a freshly-deployed
    // domain. BaseAppComponent completes it via getRedirectResult().
    signInMethod: 'redirect',
    // GA4 for contactius.app — the app reports to the SAME per-domain property/stream
    // as the contactius.app marketing landing (every hit tagged surface=app). Sends
    // via gtag through the shared analytics fan-out (see provideSneatAnalytics).
    googleAnalytics: { measurementId: 'G-CQPC6L44KX' },
  });
