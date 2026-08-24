import {
  Component,
  computed,
  EventEmitter,
  input,
  Output,
  ChangeDetectionStrategy,
} from '@angular/core';
import { IonCard, IonItemDivider } from '@ionic/angular';
import { AgeGroupID, formNexInAnimation, SpaceType } from '@sneat/core';
import { ISelectItem, SelectFromListComponent } from '@sneat/ui';

@Component({
  selector: 'sneat-age-group-form',
  templateUrl: 'age-group-form.component.html',
  animations: [formNexInAnimation],
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [SelectFromListComponent, IonCard, IonItemDivider],
})
export class AgeGroupFormComponent {
  readonly spaceType = input.required<SpaceType | undefined>();

  public readonly $ageGroup = input.required<AgeGroupID | undefined>();

  @Output() readonly ageGroupChange = new EventEmitter<
    AgeGroupID | undefined
  >();
  readonly disabled = input(false);

  public readonly hidePetOption = input<boolean>();
  public readonly hideUndisclosedOption = input<boolean>();

  protected $ageGroupLabel = computed(() => {
    const hidePetOptions = this.hidePetOption();

    if (hidePetOptions) {
      return 'Adult or child?';
    }
    return 'Adult/child or pet?';
  });

  protected readonly $ageGroupOptions = computed<readonly ISelectItem[]>(() => {
    const hidePetOptions = this.hidePetOption();

    const items: ISelectItem[] = [
      {
        id: 'adult',
        title: 'Adult',
      },
      {
        id: 'child',
        title: 'Child',
      },
    ];
    if (!hidePetOptions) {
      items.push({
        id: 'pet',
        title: 'Pet',
      });
    }
    if (!this.hideUndisclosedOption) {
      items.push({
        id: 'undisclosed',
        title: 'Undisclosed',
      });
    }
    return items;
  });

  protected onAgeGroupChanged(ageGroup: string): void {
    this.ageGroupChange.emit(ageGroup as AgeGroupID);
  }
}
