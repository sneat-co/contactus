import {
  ChangeDetectionStrategy,
  Component,
  inject,
  effect,
  signal,
  OnInit,
  runInInjectionContext,
  Injector,
  input,
} from '@angular/core';
import { IonSegment, IonSegmentButton } from '@ionic/angular';
import {
  ContactIdAndDboWithSpaceRef,
  ContactRolePet,
  NewContactBaseDboAndSpaceRef,
  RoleSpaceMember,
} from '@sneat/extension-contactus-contract';
import { ClassName } from '@sneat/ui';
import { Observable } from 'rxjs';
import { IContactAddEventArgs } from '../../contact-events';
import { NewCompanyFormComponent } from './new-company-form.component';
import { NewContactFormBaseComponent } from './new-contact-form-base.component';
import {
  NewContactFormCommand,
  NewPersonFormComponent,
} from './new-person-form.component';

import { ContactTypeAnimal } from '@sneat/extension-contactus-contract';
import { NewPetFormComponent } from './new-pet-form.component';

type NewContactFormTab = 'person' | 'pet' | 'company' | 'location';

@Component({
  imports: [
    IonSegment,
    IonSegmentButton,
    NewPersonFormComponent,
    NewCompanyFormComponent,
    NewPetFormComponent,
  ],
  providers: [{ provide: ClassName, useValue: 'NewContactFormComponent' }],
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'sneat-new-contact-form',
  templateUrl: './new-contact-form.component.html',
})
export class NewContactFormComponent
  extends NewContactFormBaseComponent
  implements OnInit
{
  protected readonly $tab = signal<NewContactFormTab | undefined>(undefined);

  readonly command = input<Observable<NewContactFormCommand>>();
  readonly selectGroupAndRole$ =
    input<Observable<IContactAddEventArgs | undefined>>();
  // When true (e.g. inside the contacts-selector modal) the person form hides
  // its own "Create contact" button and submission is driven via `command`.
  // On a full page (new-contact page) this stays false so the gated inline
  // Create button is shown.
  readonly isInModal = input(false);

  private readonly injector = inject(Injector);

  public ngOnInit(): void {
    runInInjectionContext(this.injector, () => {
      effect(() => {
        const contactType = this.$contactType();
        switch (contactType) {
          case 'person':
          case 'company':
          case 'location':
            this.$tab.set(contactType);
            break;
          case undefined:
            this.$tab.set('person');
        }
      });
    });
  }

  protected onTabChange(event: CustomEvent): void {
    const tab = event.detail.value as NewContactFormTab;
    if (tab === 'pet') {
      let contact = this.$contact();
      if (!contact?.dbo) {
        contact = {
          ...contact,
          dbo: {
            type: ContactTypeAnimal,
            roles: [RoleSpaceMember, ContactRolePet],
          },
        };
      } else {
        contact = {
          ...contact,
          dbo: {
            ...contact.dbo,
            type: ContactTypeAnimal,
            roles: [RoleSpaceMember, ContactRolePet],
          },
        };
      }
      this.contactChange.emit(contact);
    }
    this.$tab.set(tab);
  }

  protected onContactChanged(contact: NewContactBaseDboAndSpaceRef): void {
    // console.log('onContactChanged', contact);
    this.contactChange.emit(contact as ContactIdAndDboWithSpaceRef);
  }
}
