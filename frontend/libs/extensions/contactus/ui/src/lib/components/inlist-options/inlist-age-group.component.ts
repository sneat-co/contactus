import {
  Component,
  Input,
  inject,
  ChangeDetectionStrategy,
} from '@angular/core';
import {
  CONTACT_SERVICE,
  IUpdateContactRequest,
} from '@sneat/extension-contactus-contract';
import { AgeGroupID } from '@sneat/core';
import { WithSpaceInput } from '@sneat/space-services';
import { ClassName } from '@sneat/ui';
import {
  OptionEvent,
  Option,
  InlistOptionsComponent,
} from './inlist-options.component';

@Component({
  selector: 'sneat-inlist-age-group',
  template:
    '<sneat-inlist-options [options]="ageOptions" [selectedOption]="selectedOption" (optionSelected)="onAgeGroupSelected($event)"/>',
  imports: [InlistOptionsComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [{ provide: ClassName, useValue: 'InlistAgeGroupComponent' }],
})
export class InlistAgeGroupComponent extends WithSpaceInput {
  private readonly contactService = inject(CONTACT_SERVICE);

  protected selectedOption?: Option;

  // TODO: Skipped for migration because:
  //  Your application code writes to the input. This prevents migration.
  @Input({ required: true }) public contactID = '';

  protected readonly ageOptions: readonly Option[] = [
    { id: 'adult', title: 'Adult' },
    { id: 'child', title: 'Child' },
  ];

  protected onAgeGroupSelected(optionEvent: OptionEvent): void {
    optionEvent.uiEvent.preventDefault();
    optionEvent.uiEvent.stopPropagation();
    this.selectedOption = optionEvent.option;
    const spaceID = this.$spaceID();
    if (!spaceID) {
      return;
    }
    const request: IUpdateContactRequest = {
      spaceID,
      contactID: this.contactID,
      ageGroup: optionEvent.option.id as AgeGroupID,
    };
    this.contactService.updateContact(request).subscribe({
      next: () => console.log('age group updated'),
      error: (err) => {
        this.errorLogger.logError(
          err,
          'failed to update contact with age group',
        );
        setTimeout(() => (this.selectedOption = undefined), 500);
      },
    });
  }
}
