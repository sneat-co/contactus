import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  signal,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import {
  IonButton,
  IonCard,
  IonCardContent,
  IonCardHeader,
  IonCardSubtitle,
  IonCardTitle,
  IonContent,
  IonHeader,
  IonInput,
  IonItem,
  IonNote,
  IonSpinner,
  IonText,
  IonTitle,
  IonToolbar,
} from '@ionic/angular';
import { SneatApiService } from '@sneat/api';
import { SneatAuthStateService } from '@sneat/auth-core';
import { APP_INFO } from '@sneat/core';
import { switchMap } from 'rxjs/operators';

// Shape verified against the deployed API: the space id lives at the ROOT
// (spaceID), not inside `space` — the published IJoinSpaceInfoResponse
// disagrees with the wire format there.
interface IJoinInfo {
  readonly spaceID: string;
  readonly space: { readonly type: string; readonly title: string };
  readonly invite: {
    readonly status?: string;
    readonly message?: string;
    readonly from?: { readonly title?: string };
    readonly to?: { readonly title?: string };
  };
}

const NOT_FOUND =
  'We could not find this invite. It may have been withdrawn or already used.';
const UNAVAILABLE =
  'We could not load this invite right now. Check your connection and try again.';

interface IInviteLoadError {
  readonly title: string;
  readonly message: string;
  readonly retryable: boolean;
}

const INVITE_NOT_FOUND: IInviteLoadError = {
  title: 'Invite not found',
  message: NOT_FOUND,
  retryable: false,
};
const INVITE_NO_LONGER_VALID: IInviteLoadError = {
  title: 'This invite is no longer valid',
  message: 'Please ask for a new invite.',
  retryable: false,
};
const INVITE_TOO_MANY_ATTEMPTS: IInviteLoadError = {
  title: 'Too many attempts',
  message:
    'This invite was locked after too many wrong PINs. Please ask for a new invite.',
  retryable: false,
};
// Neutral on purpose: this library is shared, and neither the refusal nor
// join_info says which product's gate applied.
const INVITE_GATED: IInviteLoadError = {
  title: 'Open this invite in the app it was sent from',
  message: 'This invite can only be accepted there.',
  retryable: false,
};

// join_info described finished invites with a 200 before invite_unavailable
// existed, so the status has to be read as well as the error codes.
const FINISHED_INVITE_STATUSES: readonly (string | undefined)[] = [
  'accepted',
  'declined',
  'revoked',
  'expired',
];

function apiErrorMessage(error: unknown): string {
  const e = error as { error?: { error?: { message?: unknown } } } | null;
  const message = e?.error?.error?.message;
  return typeof message === 'string' ? message : '';
}

// A refusal that will repeat whatever the invitee does, or undefined for any
// other failure. The codes follow "forbidden: " in the message, so they are
// searched for, not expected at its start. The plain sentences are what the
// accept route answers for a finished invite.
function terminalInviteError(error: unknown): IInviteLoadError | undefined {
  const message = apiErrorMessage(error);
  if (message.includes('invite_gated')) {
    return INVITE_GATED;
  }
  if (message.includes('invite_attempts_exceeded')) {
    return INVITE_TOO_MANY_ATTEMPTS;
  }
  if (
    /invite_unavailable|invite is revoked|invite is expired|invite is already accepted/.test(
      message,
    )
  ) {
    return INVITE_NO_LONGER_VALID;
  }
  return undefined;
}

function inviteLoadError(error: unknown): IInviteLoadError {
  const terminal = terminalInviteError(error);
  if (terminal) {
    return terminal;
  }
  const status =
    typeof error === 'object' && error !== null && 'status' in error
      ? (error as { status?: unknown }).status
      : undefined;
  // 400 is an unknown invite ID and a 403 with no code is a wrong PIN. Neither
  // gets better on retry, and retrying a wrong PIN spends the invite's attempts.
  if (status === 400 || status === 403 || status === 404 || status === 410) {
    return INVITE_NOT_FOUND;
  }
  return {
    title: 'Invite temporarily unavailable',
    message: UNAVAILABLE,
    retryable: true,
  };
}

/**
 * The landing for an invite link: /join/:spaceType?id=<inviteID>#pin=<pin>.
 *
 * Shows who is invited where BEFORE asking for authentication (registration
 * wizard philosophy: the value first, the sign-in as the last step), then one
 * press joins the invitee to the Space with the roles the invite's member
 * contact carries. Proven on sneat.club, extracted for every product; the
 * host app supplies branding via APP_INFO and mounts this on an UNGUARDED
 * focused-frame route.
 *
 * NOTE(architecture): invitus is a candidate for its own extension repo — to
 * be considered (see MemberInvitesService).
 */
@Component({
  selector: 'sneat-join-space-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './join-space-page.component.html',
  styles: `
    .focused {
      max-width: 36rem;
      margin: 0 auto;
      padding-top: 1.5rem;
    }
    .wordmark {
      color: var(--ion-text-color);
      font-weight: 700;
    }
    .preview {
      border-left: 3px solid var(--ion-color-primary);
    }
  `,
  imports: [
    FormsModule,
    IonHeader,
    IonToolbar,
    IonTitle,
    IonContent,
    IonCard,
    IonCardHeader,
    IonCardTitle,
    IonCardSubtitle,
    IonCardContent,
    IonItem,
    IonInput,
    IonButton,
    IonNote,
    IonSpinner,
    IonText,
  ],
})
export class JoinSpacePageComponent {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly api = inject(SneatApiService);
  private readonly authState = inject(SneatAuthStateService);
  protected readonly appTitle = inject(APP_INFO).appTitle;

  protected readonly inviteID =
    this.route.snapshot.queryParamMap.get('id') || '';
  // The pin travels in the URL fragment so it never reaches server logs.
  protected readonly pin = (this.route.snapshot.fragment || '')
    .replace(/^pin=/, '')
    .trim();

  protected readonly $info = signal<IJoinInfo | undefined>(undefined);
  protected readonly $loadError = signal<IInviteLoadError | undefined>(
    undefined,
  );
  protected readonly $joining = signal(false);
  protected readonly $joinError = signal<string | undefined>(undefined);

  protected email = '';
  protected password = '';
  protected readonly signUpMode = signal(true);
  protected readonly authError = signal('');

  private readonly authStatus = toSignal(this.authState.authStatus);
  private readonly authUser = toSignal(this.authState.authUser);
  protected readonly isAuthenticated = computed(
    () => this.authStatus() === 'authenticated',
  );
  protected readonly signedInAs = computed(() => {
    const user = this.authUser();
    return user?.displayName || user?.email || user?.uid || '';
  });

  constructor() {
    if (!this.inviteID || !this.pin) {
      this.$loadError.set({
        title: 'Invite link incomplete',
        message:
          'This invite link is incomplete. Ask the person who invited you to send it again.',
        retryable: false,
      });
      return;
    }
    this.loadInvite();
  }

  protected loadInvite(): void {
    this.$info.set(undefined);
    this.$loadError.set(undefined);
    this.api
      .postAsAnonymous<IJoinInfo>('space/join_info', {
        inviteID: this.inviteID,
        pin: this.pin,
      })
      .subscribe({
        // A success with no usable payload is still a dead end for the
        // invitee: the API answered HTTP 200 with an EMPTY body for unknown
        // invites (sneat-core-modules#174), which left this page spinning on
        // "Loading your invite…" forever. Never trust 200 alone — the page
        // has something to show only once it has a spaceID.
        next: (info) => {
          if (!info?.spaceID) {
            this.$loadError.set(INVITE_NOT_FOUND);
          } else if (FINISHED_INVITE_STATUSES.includes(info.invite?.status)) {
            this.$loadError.set(INVITE_NO_LONGER_VALID);
          } else {
            this.$info.set(info);
          }
        },
        error: (error: unknown) => this.$loadError.set(inviteLoadError(error)),
      });
  }

  protected signInWithGoogle(): void {
    this.authError.set('');
    this.authState
      .signInWith('google.com')
      .catch((err: unknown) =>
        this.authError.set(err instanceof Error ? err.message : String(err)),
      );
  }

  protected toggleSignUp(): void {
    this.signUpMode.update((v) => !v);
    this.authError.set('');
  }

  protected continueWithEmail(): void {
    this.authError.set('');
    const attempt = this.signUpMode()
      ? this.authState.createUserWithEmailAndPassword(this.email, this.password)
      : this.authState.signInWithEmailAndPassword(this.email, this.password);
    attempt.catch((err: unknown) =>
      this.authError.set(err instanceof Error ? err.message : String(err)),
    );
  }

  protected join(): void {
    const info = this.$info();
    if (!info || this.$joining()) {
      return;
    }
    this.$joining.set(true);
    this.$joinError.set(undefined);
    const user = this.authUser();
    this.api
      // A brand-new invitee has no users/{uid} record yet, and joining runs a
      // user worker that requires one. init_user_record is idempotent
      // (create-if-missing). No authProvider is sent: the server derives the
      // account from the verified token, and Firebase reports providerId
      // "firebase" for an account with several linked providers, which the
      // endpoint rejects with 400.
      .post('users/init_user_record', {
        email: user?.email || undefined,
        emailIsVerified: user?.emailVerified ?? false,
        names: user?.displayName ? { fullName: user.displayName } : undefined,
      })
      .pipe(
        switchMap(() =>
          // accept_personal_invite is the CLAIM path: it links the invitee's
          // account to the invite's member contact (roles included) and adds
          // them to the space. space/join_space is a members-only operation
          // and 401s for the invitee.
          this.api.post('invites/accept_personal_invite', {
            spaceID: info.spaceID,
            inviteID: this.inviteID,
            pin: this.pin,
            operation: 'accept',
          }),
        ),
      )
      .subscribe({
        next: () => {
          void this.router.navigate(['space', info.space.type, info.spaceID]);
        },
        error: (err: unknown) => {
          this.$joining.set(false);
          const terminal = terminalInviteError(err);
          if (terminal) {
            this.$loadError.set(terminal);
            return;
          }
          const e = err as {
            error?: { error?: { message?: string }; message?: string };
            message?: string;
          };
          this.$joinError.set(
            e?.error?.error?.message ||
              e?.error?.message ||
              e?.message ||
              'We could not join you. Please try again.',
          );
        },
      });
  }
}
