import { TitleCasePipe } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  EventEmitter,
  input,
  Input,
  Output,
  inject,
} from '@angular/core';
import {
  AlertController,
  IonBadge,
  IonButton,
  IonButtons,
  IonCheckbox,
  IonIcon,
  IonItem,
  IonItemOption,
  IonItemOptions,
  IonLabel,
  IonText,
  IonTextarea,
} from '@ionic/angular';
import {
  CountryFlagPipe,
  CountryTitle,
  GenderColorPipe,
  GenderIconNamePipe,
} from '@sneat/components';
import {
  CONTACT_SERVICE,
  ContactRole,
  IContactWithBrief,
  IContactWithCheck,
} from '@sneat/extension-contactus-contract';
import { IRelatedTo } from '@sneat/dto';
import { ISpaceContext } from '@sneat/space-models';
import { SpaceNavService } from '@sneat/space-services';
import { ClassName, SneatBaseComponent } from '@sneat/ui';
import { getContactTitle, PersonTitle } from '../../pipes';
import { ICheckChangedArgs } from '../contacts-checklist';
import { RelatedAsComponent } from './related-as.component';

@Component({
  selector: 'sneat-contacts-list-item',
  templateUrl: './contacts-list-item.component.html',
  styleUrls: ['./contacts-list-item.component.scss'],
  imports: [
    CountryTitle,
    CountryFlagPipe,
    GenderIconNamePipe,
    PersonTitle,
    TitleCasePipe,
    GenderColorPipe,
    RelatedAsComponent,
    IonItem,
    IonIcon,
    IonLabel,
    IonBadge,
    IonText,
    IonButtons,
    IonButton,
    IonCheckbox,
    IonTextarea,
    IonItemOptions,
    IonItemOption,
  ],
  providers: [
    {
      provide: ClassName,
      useValue: 'ContactsListItemComponent',
    },
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ContactsListItemComponent extends SneatBaseComponent {
  private readonly spaceNavService = inject(SpaceNavService);
  private readonly contactService = inject(CONTACT_SERVICE);
  private readonly alertCtrl = inject(AlertController);

  public readonly $contact = input.required<IContactWithCheck>();
  public readonly $contactID = computed(() => this.$contact().id);
  public readonly $space = input.required<ISpaceContext>();

  readonly hideCheckbox = input(false);
  // TODO: Skipped for migration because:
  //  Your application code writes to the input. This prevents migration.
  @Input() excludeRole?: ContactRole;
  readonly showAddress = input(false);
  readonly showBorder = input<'full' | 'inset' | 'none'>();
  readonly hideRoles = input<string[]>([
    '--',
    'creator',
    'contributor',
    'owner',
    'space_member',
  ]);

  // The `relatedTo` input is not used at the moment
  // as in related contacts we set showRelatedAs=false
  // as we are already grouping by related.
  // TODO: We need to use this in the `/space/contacts` page to show relationship to the current user.
  // TODO: Skipped for migration because:
  //  This input is used in a control flow expression (e.g. `@if` or `*ngIf`)
  //  and migrating would break narrowing currently.
  @Input() relatedTo?: IRelatedTo;
  readonly showRelatedAs = input(true);

  readonly showRelatedItems = input<boolean>();
  // protected get relatedContacts(): readonly IIdAndBrief<IRelatedItem>[] {
  // 	return []; // zipMapBriefsWithIDs(this.contact?.dto?.related);
  // }

  @Output() public readonly checkChange = new EventEmitter<ICheckChangedArgs>();

  protected checkboxChanged(event: CustomEvent): void {
    event.stopPropagation();
    event.preventDefault();
    const args: ICheckChangedArgs = {
      event,
      id: this.$contact().id,
      checked: !!event.detail.checked,
      resolve: () => void 0,
      reject: () => void 0,
    };
    this.checkChange.emit(args);
  }

  hideRole(role: string): boolean {
    return this.hideRoles().includes(role) || role == this.excludeRole;
  }

  // @Input() clicked: (contactID: string, event: Event) => void = () => void 0;

  readonly contactClicked = input(
    (event: Event, contact: IContactWithBrief): void => {
      this.console.log(
        `ContactsListItemComponent.contactClicked(contact{id=${contact.id})`,
      );
      event.stopPropagation();
      event.preventDefault();
      this.spaceNavService
        .navigateForwardToSpacePage(this.$space(), `contact/${contact.id}`, {
          state: { contact },
        })
        .catch(
          this.errorLogger.logErrorHandler(
            'failed to navigate to contact page',
          ),
        );
    },
  );

  /**
   * Asks, then archives the contact. Archiving ends the access of a contact
   * bound to a user, whatever their roles. It also archives the contacts under
   * this one; a list item cannot tell whether there are any, so it always asks.
   */
  async archiveContact(): Promise<void> {
    const spaceID = this.$space().id;
    const contact = this.$contact();
    if (!spaceID || !contact?.id) {
      return;
    }
    const loses = contact.brief.userID
      ? 'They will lose access to this Space. Restoring them later does not give it back. '
      : '';
    try {
      const alert = await this.alertCtrl.create({
        header: `Archive ${getContactTitle(contact)}?`,
        message: `${loses}Contacts listed under them are archived too and lose any access.`,
        buttons: [
          { text: 'Cancel', role: 'cancel' },
          {
            text: 'Archive',
            role: 'destructive',
            handler: () => this.setArchived(spaceID, contact.id),
          },
        ],
      });
      await alert.present();
    } catch (err) {
      this.errorLogger.logError(err, 'Failed to ask before archiving');
    }
  }

  private setArchived(spaceID: string, contactID: string): void {
    this.contactService
      .setContactsStatus({
        status: 'archived',
        spaceID,
        contactIDs: [contactID],
      })
      .subscribe({
        next: () => {
          // Success - no action needed
        },
        error: this.errorLogger.logError,
      });
  }
}
