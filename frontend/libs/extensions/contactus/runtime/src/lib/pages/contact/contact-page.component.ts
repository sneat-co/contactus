import { NgComponentOutlet } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  signal,
} from '@angular/core';
import {
  IonBackButton,
  IonButton,
  IonButtons,
  IonContent,
  IonHeader,
  IonIcon,
  IonMenuButton,
  IonTitle,
  IonToolbar,
} from '@ionic/angular';
import { ISaveEvent } from '@sneat/components';
import {
  ContactDetailsComponent,
  PersonTitle,
} from '@sneat/extension-contactus-ui';
import { SneatNavService } from '@sneat/core';
import {
  IAddress,
  IContactRequest,
  IUpdateContactRequest,
} from '@sneat/extension-contactus-contract';
import { ContactService, ContactusServicesModule } from '../../services';
import { SpaceServiceModule } from '@sneat/space-services';
import { ClassName } from '@sneat/ui';
import { ContactBasePage } from '../contact-base-page';
import {
  CONTACT_BUDGET_SECTION,
  IContactProfile,
  IContactProfileRef,
} from '../../services/contact-profile';
import { ContactProfileEditorComponent } from './contact-profile-editor.component';

@Component({
  selector: 'sneat-contact-page',
  templateUrl: './contact-page.component.html',
  imports: [
    ContactDetailsComponent,
    ContactProfileEditorComponent,
    NgComponentOutlet,
    ContactusServicesModule,
    SpaceServiceModule,
    PersonTitle,
    IonHeader,
    IonToolbar,
    IonButtons,
    IonBackButton,
    IonTitle,
    IonButton,
    IonIcon,
    IonMenuButton,
    IonContent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  styles: `
    .contact-space-title {
      display: block;
      font-size: .75rem;
      font-weight: normal;
    }
  `,
  providers: [{ provide: ClassName, useValue: 'ContactPageComponent' }],
})
export class ContactPageComponent extends ContactBasePage {
  private readonly contactsService = inject(ContactService);
  private readonly sneatNavService = inject(SneatNavService);

  protected readonly budgetSection = inject(CONTACT_BUDGET_SECTION, {
    optional: true,
  });
  protected readonly $contactRef = computed<IContactProfileRef | undefined>(() => {
    const spaceID = this.$space().id;
    const contactID = this.$contactID();
    return spaceID && contactID ? { spaceID, contactID } : undefined;
  });
  protected readonly $contactSpaceTitle = computed(
    () => this.$space().dbo?.title || this.$space().brief?.title || 'Contacts',
  );
  protected readonly $canEditContact = computed(
    () => (this.$contact()?.dbo?.type ?? this.$contact()?.brief?.type) === 'person',
  );
  private readonly $editTarget = signal<IContactProfileRef | undefined>(undefined);
  private readonly $savedContact = signal<IContactProfile | undefined>(undefined);

  protected readonly $activeEditor = computed(() => {
    const target = this.$editTarget();
    return this.matchesCurrentContact(target) ? target : undefined;
  });
  protected readonly $savedTitle = computed(() => {
    const saved = this.$savedContact();
    return saved && this.matchesCurrentContact({
      spaceID: saved.spaceID,
      contactID: saved.id,
    }) ? saved.title : undefined;
  });

  protected segment: 'contact' | 'members' | 'assets' = 'contact';

  constructor() {
    super(inject(ContactService));
    this.defaultBackPage = 'contacts';
  }

  protected editContact(): void {
    this.$editTarget.set(this.$contactRef());
    this.$savedContact.set(undefined);
  }

  protected closeEditor(): void {
    this.$editTarget.set(undefined);
  }

  protected contactProfileSaved(saved: IContactProfile): void {
    this.$savedContact.set(saved);
    this.closeEditor();
  }

  private matchesCurrentContact(target?: IContactProfileRef): boolean {
    const current = this.$contactRef();
    return !!current && current.spaceID === target?.spaceID &&
      current.contactID === target.contactID;
  }

  // TODO: use or remove
  private watchChildContacts(): void {
    const contactID = this.$contactID();
    if (!contactID) {
      return;
    }
    const space = this.space;
    if (!space) {
      return;
    }
    this.contactsService
      .watchChildContacts(space, contactID)
      .pipe(this.takeUntilDestroyed())
      .subscribe({
        // eslint-disable-next-line @typescript-eslint/no-unused-vars
        next: (_children) => {
          // Handle children if needed
        },
        error: this.errorLogger.logErrorHandler('failed to get child contacts'),
      });
  }

  // TODO: use or remove
  protected saveAddress(save: ISaveEvent<IAddress>): void {
    const spaceID = this.space?.id,
      contactID = this.$contactID(),
      address = save.object;

    if (!spaceID || !contactID || !address) {
      save.error('Can not save address without team and contact context');
      return;
    }

    const request: IUpdateContactRequest = {
      spaceID,
      contactID,
      address,
    };

    this.contactService.updateContact(request).subscribe({
      next: () => save.success(),
      error: save.error,
    });
  }

  protected deleteContact(): void {
    const contact = this.$contact();
    if (!contact) {
      return;
    }
    if (
      !confirm(
        `Are you sure you want to delete contact "${contact.brief?.title}"?`,
      )
    ) {
      return;
    }
    const request: IContactRequest = {
      spaceID: this.space.id,
      contactID: contact.id,
    };

    this.contactsService.deleteContact(request).subscribe({
      next: () => {
        this.sneatNavService.goBack(`/space/${this.space?.id}/contacts`);
      },
      error: this.errorLogger.logErrorHandler('failed to delete contact'),
    });
  }
}
