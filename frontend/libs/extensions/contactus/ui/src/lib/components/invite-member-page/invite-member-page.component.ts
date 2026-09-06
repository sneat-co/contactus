import { Location } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  signal,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { map } from 'rxjs/operators';
import {
  IonBackButton,
  IonButton,
  IonButtons,
  IonCard,
  IonContent,
  IonHeader,
  IonIcon,
  IonInput,
  IonItem,
  IonLabel,
  IonMenuButton,
  IonText,
  IonTextarea,
  IonTitle,
  IonToolbar,
} from '@ionic/angular';
import {
  SpaceBaseComponent,
  SpaceComponentBaseParams,
} from '@sneat/space-components';
import { SpaceServiceModule } from '@sneat/space-services';
import { ClassName } from '@sneat/ui';
import {
  IMemberInviteLink,
  MemberInvitesService,
  memberInviteErrorMessage,
} from '../../services/member-invites.service';

/**
 * Invites a person into the current Space with a role: creates the member
 * contact (contactus) and mints a personal invite link (invitus). The link is
 * shown for the organiser to share; claiming it links the invitee's account
 * to the member contact, role included. Proven on sneat.club, extracted for
 * every product; the role comes from the route param (`invite/:role`), so a
 * product's role vocabulary lives in its routing, not here.
 *
 * NOTE(architecture): invitus is a candidate for its own extension repo — to
 * be considered (see MemberInvitesService).
 */
@Component({
  selector: 'sneat-invite-member-page',
  templateUrl: './invite-member-page.component.html',
  imports: [
    SpaceServiceModule,
    FormsModule,
    IonBackButton,
    IonButton,
    IonButtons,
    IonCard,
    IonContent,
    IonHeader,
    IonIcon,
    IonInput,
    IonItem,
    IonLabel,
    IonMenuButton,
    IonText,
    IonTextarea,
    IonTitle,
    IonToolbar,
  ],
  providers: [
    { provide: ClassName, useValue: 'InviteMemberPageComponent' },
    SpaceComponentBaseParams,
    MemberInvitesService,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class InviteMemberPageComponent extends SpaceBaseComponent {
  private readonly memberInvites = inject(MemberInvitesService);
  private readonly location = inject(Location);

  private readonly $routeRole = toSignal(
    this.route.paramMap.pipe(map((p) => p.get('role'))),
  );
  protected readonly $role = computed(() => this.$routeRole() || 'member');

  protected firstName = '';
  protected lastName = '';
  protected email = '';
  protected message = '';
  protected readonly $busy = signal(false);
  protected readonly $error = signal<string | undefined>(undefined);
  protected readonly $link = signal<string | undefined>(undefined);
  protected readonly $copied = signal(false);
  protected readonly $emailedTo = signal<string | undefined>(undefined);

  protected create(): void {
    const spaceID = this.$spaceID();
    const firstName = this.firstName.trim();
    if (!spaceID || !firstName || this.$busy()) {
      return;
    }
    this.$error.set(undefined);
    this.$busy.set(true);
    this.memberInvites
      .invitePersonToSpace(
        spaceID,
        this.$role(),
        firstName,
        this.lastName.trim(),
        this.message.trim(),
        this.email.trim() || undefined,
        this.currentUserId,
      )
      .pipe(this.takeUntilDestroyed())
      .subscribe({
        next: (invite) => {
          this.$busy.set(false);
          this.$emailedTo.set(this.email.trim() || undefined);
          this.$link.set(this.composeJoinLink(invite));
        },
        error: (err) => {
          this.$busy.set(false);
          this.$error.set(
            memberInviteErrorMessage(err, 'We could not create the invite.'),
          );
          this.errorLogger.logError(err, 'Failed to invite a member');
        },
      });
  }

  // The join page route is /join/:spaceType?id=<inviteID>#pin=<pin> — the
  // platform's SMS-invite URL shape; the pin travels in the fragment so it
  // never reaches server logs. prepareExternalUrl folds in the app's base
  // href (e.g. /app/).
  private composeJoinLink(invite: IMemberInviteLink): string {
    const path = this.location.prepareExternalUrl(
      `/join/${this.$spaceType() || 'space'}?id=${invite.inviteID}`,
    );
    return `${window.location.origin}${path}#pin=${invite.pin}`;
  }

  protected copyLink(): void {
    const link = this.$link();
    if (!link) {
      return;
    }
    navigator.clipboard
      .writeText(link)
      .then(() => this.$copied.set(true))
      .catch(this.errorLogger.logErrorHandler('Failed to copy invite link'));
  }

  protected shareLink(): void {
    const link = this.$link();
    if (!link || !navigator.share) {
      return;
    }
    const spaceTitle = this.$space().brief?.title || 'our space';
    navigator
      .share({ title: `Join ${spaceTitle}`, url: link })
      .catch(() => undefined); // user cancelling the share sheet is not an error
  }

  protected readonly canShare =
    typeof navigator !== 'undefined' && !!navigator.share;

  protected inviteAnother(): void {
    this.memberInvites.resetPendingMember();
    this.firstName = '';
    this.lastName = '';
    this.email = '';
    this.message = '';
    this.$link.set(undefined);
    this.$copied.set(false);
    this.$emailedTo.set(undefined);
  }
}
