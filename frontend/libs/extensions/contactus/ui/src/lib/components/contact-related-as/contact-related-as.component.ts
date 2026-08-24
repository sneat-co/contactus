import { Component, ChangeDetectionStrategy, input } from '@angular/core';
import { IContactContext } from '@sneat/extension-contactus-contract';

@Component({
  selector: 'sneat-contact-related-as',
  templateUrl: './contact-related-as.component.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [],
})
export class ContactRelatedAsComponent {
  public readonly contact = input.required<IContactContext | undefined>();
}
