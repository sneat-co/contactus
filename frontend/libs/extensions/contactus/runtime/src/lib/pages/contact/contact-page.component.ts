import { NgComponentOutlet } from '@angular/common';
import { ParamMap } from '@angular/router';
import { catchError, distinctUntilChanged, EMPTY, filter, map, Observable, switchMap } from 'rxjs';
import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  computed,
  ElementRef,
  inject,
  Injector,
  linkedSignal,
  viewChild,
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
  IContactBrief,
  IContactDbo,
  IContactRequest,
  IUpdateContactRequest,
} from '@sneat/extension-contactus-contract';
import { ContactService, ContactusServicesModule } from '../../services';
import { SpaceServiceModule } from '@sneat/space-services';
import { ISpaceItemNavContext } from '@sneat/space-models';
import { ClassName } from '@sneat/ui';
import { ContactBasePage } from '../contact-base-page';
import {
  CONTACT_BUDGET_SECTION,
  IContactProfile,
  IContactProfileRef,
} from '../../services/contact-profile';
import { ContactProfileEditorComponent } from './contact-profile-editor.component';
import { profileDisplayName } from './profile-display-name';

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
    ion-button[hidden] {
      display: none;
    }
    .save-status {
      margin-block: 0;
    }
    .save-status:not(:empty) {
      margin-block: 1rem;
    }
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

  private readonly injector = inject(Injector);
  private readonly editButton = viewChild<unknown, ElementRef<HTMLElement>>(
    'editButton', { read: ElementRef },
  );
  private readonly contactTitle = viewChild<ElementRef<HTMLSpanElement>>('contactTitle');

  protected readonly budgetSection = inject(CONTACT_BUDGET_SECTION, {
    optional: true,
  });
  protected readonly $contactRef = computed<IContactProfileRef | undefined>(() => {
    const spaceID = this.$space().id;
    const contactID = this.$contactID();
    return spaceID && contactID ? { spaceID, contactID } : undefined;
  }, {
    equal: (a, b) => a?.spaceID === b?.spaceID && a?.contactID === b?.contactID,
  });
  protected readonly $contactSpaceTitle = computed(
    () => this.$space().dbo?.title || this.$space().brief?.title || 'Contacts',
  );
  protected readonly $matchingContact = computed(() => {
    const ref = this.$contactRef();
    const contact = this.$contact();
    return ref && contact?.id === ref.contactID && contact.space.id === ref.spaceID &&
      (contact.dbo || contact.brief) ? contact : undefined;
  });
  protected readonly $isPerson = computed(() => {
    const contact = this.$matchingContact();
    return (contact?.dbo?.type ?? contact?.brief?.type) === 'person';
  });
  protected readonly $canEditContact = computed(() => {
    const contact = this.$matchingContact();
    const dbo = contact?.dbo;
    if (!this.$isPerson() || !dbo || !('status' in dbo) || dbo.status !== 'active') {
      return false;
    }
    const roles = dbo.roles ?? [];
    const briefRoles = contact.brief?.roles;
    if (roles.includes('excluded') || roles.includes('ex-member')) {
      return false;
    }
    return !briefRoles || (roles.length === briefRoles.length &&
      roles.every((role) => briefRoles.includes(role)) &&
      briefRoles.every((role) => roles.includes(role)));
  });
  private readonly $livePersonTitle = computed(() => {
    const current = this.$matchingContact();
    const person = current?.dbo ?? current?.brief;
    if (person?.type !== 'person') {
      return undefined;
    }
    return profileDisplayName({ ...person.names, nickname: person.names?.nickName }) ||
      person.title || person.shortTitle;
  });

  protected readonly $loadedContactRef = computed(() =>
    this.$matchingContact()?.dbo ? this.$contactRef() : undefined,
  );
  private readonly $liveRevision = computed(() => {
    const dbo = this.$loadedContactRef() && this.$contact()?.dbo;
    if (!dbo) {
      return -1;
    }
    return 'v' in dbo && typeof dbo.v === 'number' ? dbo.v : 0;
  });
  protected readonly $activeEditor = linkedSignal<IContactProfileRef | undefined, IContactProfileRef | undefined>({
    source: this.$contactRef,
    computation: () => undefined,
  });
  protected readonly $saveConfirmed = linkedSignal({
    source: this.$contactRef,
    computation: () => false,
  });
  protected readonly $pendingSave = linkedSignal({
    source: () => ({ ref: this.$contactRef(), revision: this.$liveRevision() }),
    computation: ({ ref, revision }, previous): IContactProfile | undefined => {
      const saved = previous?.value;
      return saved && ref === previous?.source.ref && revision < saved.revision ? saved : undefined;
    },
  });

  protected readonly $headerTitle = computed(() =>
    this.$pendingSave()?.title || this.$livePersonTitle() || (this.$isPerson() ? 'Contact' : undefined),
  );
  protected readonly $detailsDisplayName = computed(() => {
    const pending = this.$pendingSave();
    if (pending) {
      return profileDisplayName(pending) || pending.fallbackTitle || '';
    }
    return this.$isPerson() ? this.$livePersonTitle() ?? '' : undefined;
  });

  protected segment: 'contact' | 'members' | 'assets' = 'contact';

  constructor() {
    super(inject(ContactService));
    this.defaultBackPage = 'contacts';
  }

  protected override setItemContext(item?: ISpaceItemNavContext<IContactBrief, IContactDbo>): void {
    // The base setter merges on contact ID alone. A route context must never
    // inherit data from a prior Space, even when the contact IDs match.
    this.$item.set(item ?? { id: '', space: { id: '' } });
  }

  protected override trackRouteParamItemID(paramMap$: Observable<ParamMap>): void {
    paramMap$.pipe(
      map((params) => ({
        spaceID: params.get('spaceID'),
        contactID: params.get('contactID'),
      })),
      distinctUntilChanged((a, b) => a.spaceID === b.spaceID && a.contactID === b.contactID),
      switchMap(({ spaceID, contactID }) => {
        if (!spaceID || !contactID) {
          this.setItemContext(undefined);
          return EMPTY;
        }

        const routeSpace = this.$space();
        const space = routeSpace.id === spaceID ? routeSpace : { id: spaceID };
        const current = this.$item();
        if (current.id !== contactID || current.space.id !== spaceID) {
          this.setItemContext({ id: contactID, space });
        }
        return this.contactsService.watchContactById(space, contactID).pipe(
          filter((contact) => contact.id === contactID && contact.space.id === spaceID),
          catchError((error: unknown) => {
            this.errorLogger.logError(error, 'failed to watch contact');
            return EMPTY;
          }),
        );
      }),
      this.takeUntilDestroyed(),
    ).subscribe((contact) => this.setItemContext(contact));
  }

  protected editContact(): void {
    if (!this.$canEditContact()) {
      return;
    }
    this.$activeEditor.set(this.$contactRef());
    this.$saveConfirmed.set(false);
  }

  protected closeEditor(): void {
    const ref = this.$contactRef();
    this.$activeEditor.set(undefined);
    afterNextRender(() => {
      if (ref === this.$contactRef() && !this.$activeEditor()) {
        const shadow = this.editButton()?.nativeElement.shadowRoot;
        const button = shadow?.querySelector('button');
        button?.focus();
        if (!button || shadow?.activeElement !== button) {
          this.contactTitle()?.nativeElement.focus();
        }
      }
    }, { injector: this.injector });
  }

  protected contactProfileSaved(saved: IContactProfile): void {
    const target = this.$activeEditor();
    if (target?.spaceID !== saved.spaceID || target.contactID !== saved.id) {
      return;
    }
    if (this.$liveRevision() < saved.revision) {
      this.$pendingSave.set(saved);
    }
    this.$saveConfirmed.set(true);
    this.closeEditor();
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
    const contact = this.$matchingContact();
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
