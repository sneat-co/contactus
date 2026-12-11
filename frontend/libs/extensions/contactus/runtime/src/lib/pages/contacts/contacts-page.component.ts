import {
  ChangeDetectionStrategy,
  Component,
  computed,
  OnDestroy,
  signal,
  inject,
} from '@angular/core';
import {
  IonBackButton,
  IonButton,
  IonButtons,
  IonContent,
  IonFooter,
  IonHeader,
  IonIcon,
  IonLabel,
  IonMenuButton,
  IonTitle,
  IonToolbar,
} from '@ionic/angular';
import {
  ContactsComponent,
  ContactsComponentCommand,
  ContactsComponentCommandName,
} from '@sneat/extension-contactus-ui';
import { setHrefQueryParam } from '@sneat/core';
import {
  addSpace,
  ContactRole,
  IContactWithCheck,
} from '@sneat/extension-contactus-contract';
import {
  SpacePageTitleComponent,
  SpaceItemsBaseComponent,
} from '@sneat/space-components';
import { ContactusServicesModule, ContactusSpaceService } from '../../services';
import { SpaceServiceModule } from '@sneat/space-services';
import { ClassName } from '@sneat/ui';
import { catchError, EMPTY, map, Subject, switchMap, tap } from 'rxjs';

@Component({
  imports: [
    SpacePageTitleComponent,
    ContactusServicesModule,
    SpaceServiceModule,
    ContactsComponent,
    IonHeader,
    IonToolbar,
    IonButtons,
    IonBackButton,
    IonButtons,
    IonButton,
    IonBackButton,
    IonTitle,
    IonIcon,
    IonFooter,
    IonLabel,
    IonContent,
    IonMenuButton,
  ],
  providers: [{ provide: ClassName, useValue: 'ContactsPageComponent' }],
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'sneat-contacts-page',
  templateUrl: './contacts-page.component.html',
})
export class ContactsPageComponent
  extends SpaceItemsBaseComponent
  implements OnDestroy
{
  private readonly contactusSpaceService = inject(ContactusSpaceService);

  protected readonly $allContacts = signal<
    undefined | readonly IContactWithCheck[]
  >(undefined);

  // public readonly $filter = signal<string>('');
  public readonly $role = signal<ContactRole | undefined>(undefined);
  public readonly $group = signal<string | undefined>(undefined);

  protected $pageTitle = computed(() => {
    const role = this.$role();
    if (role) {
      return `${role.toUpperCase() + role.substr(1)}s`;
    }
    return 'Contacts';
  });

  protected readonly $selectedContacts = computed(() =>
    this.$allContacts()?.filter((c) => c.isChecked),
  );

  constructor() {
    super('');
    const role = location.pathname.match(/(applicant|landlord|tenant)/);
    if (role) {
      this.$role.set(role[1] as ContactRole);
    }

    // const allContacts = window.history.state.contacts as IContactWithSpace[];
    // if (allContacts) {
    // 	this.$allContacts.set(allContacts);
    // }

    this.route.queryParamMap.pipe(this.takeUntilDestroyed()).subscribe({
      next: (q) => {
        this.$role.set((q.get('role') as ContactRole) || undefined);
        this.$group.set(q.get('group') || undefined);
      },
    });
    // One contacts watch per space: switchMap ends the previous space's watch
    // when the space changes, clears the old space's contacts first, and a
    // failed watch does not stop the next space's. It is correct with any
    // @sneat/space-components version, including those before the
    // spaceIDChanged$ replay fix (sneat-libs#226).
    this.spaceIDChanged$
      .pipe(
        // Another space's contacts must not show while this one's load.
        tap(() => this.$allContacts.set(undefined)),
        switchMap((spaceID) =>
          spaceID
            ? this.contactusSpaceService.watchContactBriefs(spaceID).pipe(
                map((contacts) => ({ spaceID, contacts })),
                // A failed watch is reported; the next space still loads.
                catchError((err) => {
                  this.errorLogger.logError(err, 'Failed to load contacts');
                  return EMPTY;
                }),
              )
            : EMPTY,
        ),
        this.takeUntilDestroyed(),
      )
      .subscribe({
        next: ({ spaceID, contacts }) => {
          const space = this.$space();
          if (space.id !== spaceID) {
            return;
          }
          this.setSpaceContacts(contacts.map(addSpace(space)) || []);
        },
        error: this.errorLogger.logErrorHandler('Failed to load contacts'),
      });
  }

  protected $titleIcon = computed(() => {
    switch (this.$role()) {
      case 'tenant':
        return '🤠';
      case 'landlord':
        return '🤴';
      case 'applicant':
        return '🤔';
      default:
        return '📇';
    }
  });

  private readonly setSpaceContacts = (contacts: IContactWithCheck[]): void => {
    this.$allContacts.set(contacts);
  };

  protected onRoleChanged(role?: ContactRole): void {
    this.$role.set(role);
    const url = setHrefQueryParam('role', role || '');
    history.replaceState(undefined, document.title, url);
  }

  protected readonly command = new Subject<ContactsComponentCommand>();

  protected sendCommand(
    event: Event,
    name: ContactsComponentCommandName,
  ): void {
    this.command.next({ name, event });
  }

  public override ngOnDestroy(): void {
    this.command.complete();
    super.ngOnDestroy();
  }
}
