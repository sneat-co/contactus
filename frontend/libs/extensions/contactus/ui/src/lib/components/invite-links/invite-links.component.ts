import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import {
  IonButton,
  IonIcon,
  IonLabel,
  IonSkeletonText,
  NavController,
} from '@ionic/angular';
import { IIdAndOptionalDbo } from '@sneat/core';
import { ErrorLogger, IErrorLogger } from '@sneat/core';
import {
  CONTACTUS_NAV_SERVICE,
  IContactusSpaceDbo,
} from '@sneat/extension-contactus-contract';
import { SpaceNavService } from '@sneat/space-services';
import { SneatUserService } from '@sneat/auth-core';

export const stringHash = (s: string): number => {
  let hash = 0;
  if (!s.length) {
    return hash;
  }
  for (let i = 0; i < s.length; i++) {
    const char = s.charCodeAt(i);

    hash = (hash << 5) - hash + char;

    hash = hash & hash; // Convert to 32bit integer
  }
  return hash;
};

@Component({
  selector: 'sneat-invite-links',
  templateUrl: './invite-links.component.html',
  styleUrls: ['./invite-links.component.scss'],
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [FormsModule, IonSkeletonText, IonButton, IonIcon, IonLabel],
})
export class InviteLinksComponent {
  readonly userService = inject(SneatUserService);
  private readonly navService = inject(SpaceNavService);
  private readonly navController = inject(NavController);
  private readonly errorLogger = inject<IErrorLogger>(ErrorLogger);
  private readonly contactusNavService = inject(CONTACTUS_NAV_SERVICE);

  public readonly contactusSpace =
    input<IIdAndOptionalDbo<IContactusSpaceDbo>>();

  /** The space's type: the join page is mounted at `join/:spaceType`. */
  public readonly spaceType = input<string>();

  private readonly $currentUserID = toSignal(this.userService.userChanged, {
    initialValue: this.userService.currentUserID,
  });

  /** The mass-invite links; none until the space and the user are known. */
  public readonly $inviteUrlsFor = computed<
    { readonly contributors: string; readonly spectators: string } | undefined
  >(() => {
    const uid = this.$currentUserID();
    const spaceID = this.contactusSpace()?.id;
    const spaceType = this.spaceType();
    if (!uid || !spaceID || !spaceType) {
      // A link without the space ID and type would open no join page.
      return undefined;
    }
    const getPin = (role: 'contributor' | 'spectator'): number =>
      Math.abs(stringHash(`${spaceID}-${role}-${uid}`));
    // Apps mount JoinSpacePageComponent at `join/:spaceType`; it reads the
    // space ID from `?id=` and the PIN from the fragment.
    const url = `${document.baseURI}join/${encodeURIComponent(spaceType)}?id=${encodeURIComponent(spaceID)}#pin=`;
    return {
      contributors: url + getPin('contributor'),
      spectators: url + getPin('spectator'),
    };
  });

  goNewMember(event?: Event): void {
    if (event) {
      event.preventDefault();
      event.stopPropagation();
    }
    const space = this.contactusSpace();
    if (!space?.id) {
      this.errorLogger.logError(
        'Not able to navigate to space member is spaceId is now known',
      );
      return;
    }
    this.contactusNavService
      .navigateToAddMember({ id: space.id })
      .catch(
        this.errorLogger.logErrorHandler('Failed to navigate to add member'),
      );
  }

  copy(s: string): void {
    if (navigator.clipboard) {
      navigator.clipboard
        .writeText(s)
        .catch((err) =>
          this.errorLogger.logError(
            err,
            'Failed to copy invite URL to clipboard',
          ),
        );
    }
  }
}
