/*
 *  Copyright 2026 The InfiniFlow Authors. All Rights Reserved.
 *
 *  Licensed under the Apache License, Version 2.0 (the "License");
 *  you may not use this file except in compliance with the License.
 *  You may obtain a copy of the License at
 *
 *      http://www.apache.org/licenses/LICENSE-2.0
 *
 *  Unless required by applicable law or agreed to in writing, software
 *  distributed under the License is distributed on an "AS IS" BASIS,
 *  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 *  See the License for the specific language governing permissions and
 *  limitations under the License.
 */

import { PageFrame } from '@/components/page-frame';
import { SettingsFormLayout } from '@/components/settings-form-layout';
import { Button } from '@/components/ui/button';
import { Form } from '@/components/ui/form';
import { CompilationTemplateKind } from '@/constants/compilation';
import { ICompilationTemplateBuiltin } from '@/interfaces/database/compilation-template';
import { Plus } from 'lucide-react';
import {
  FormEvent,
  MouseEvent,
  ReactNode,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import { useFieldArray, useWatch } from 'react-hook-form';
import { useTranslation } from 'react-i18next';

import { BlueprintSection } from './components/blueprint-section';
import { CompilationTemplateEditorSidebar } from './sidebar';
import { JsonPreview } from './components/json-preview';
import { TemplateConfiguration } from './components/template-configuration';
import { CompilationTemplateEditorView } from './constant';
import { CompilationTemplateGroupSaveResult } from './hooks/use-compilation-template-group-submit';
import { useEditNextCompilationTemplateGroup } from './hooks/use-edit-next-compilation-template-group';
import { buildConfigFromBuiltin } from './utils';
import {
  draftFromSections,
  OntologySection,
  validateDraft,
} from './ontology/model';

/**
 * Form state the surrounding page needs to render its own header: the
 * compiled-output panels ask about the model the form is declaring, so they
 * cannot live inside the editor without leaking into the create dialog.
 */
export type CompilationTemplateGroupEditorState = {
  isOntology: boolean;
  templateId?: string;
  /**
   * Canvas history. The header owns the buttons because it is where the design
   * puts them, but the stack belongs to the form, so the editor hands both the
   * state and the two callbacks up.
   */
  canUndo: boolean;
  canRedo: boolean;
  onUndo: () => void;
  onRedo: () => void;
  /** Whether the form differs from what is stored, for the save badge. */
  isDirty: boolean;
};

type CompilationTemplateGroupEditorProps = {
  id?: string;
  lockedTemplate?: ICompilationTemplateBuiltin;
  onSuccess: (result: CompilationTemplateGroupSaveResult) => void;
  onCancel: () => void;
  cancelText: string;
  renderHeader?: (state: CompilationTemplateGroupEditorState) => ReactNode;
  sidebarCollapsed?: boolean;
  onSidebarCollapse?: () => void;
};

function unusedTemplateName(label: string, names: string[]) {
  if (!names.includes(label)) {
    return label;
  }
  let suffix = 2;
  while (names.includes(`${label}(${suffix})`)) {
    suffix += 1;
  }
  return `${label}(${suffix})`;
}

// Shared body of the edit-next route page and the create dialog: template tabs,
// secondary navigation, configuration/JSON content, and the cancel/save footer.
// The parent must give it a bounded-height flex column to fill.
export function CompilationTemplateGroupEditor({
  id,
  lockedTemplate,
  onSuccess,
  onCancel,
  cancelText,
  renderHeader,
  sidebarCollapsed = false,
  onSidebarCollapse,
}: CompilationTemplateGroupEditorProps) {
  const { t } = useTranslation();
  const { form, kindOptions, builtins, onSubmit, isLoading } =
    useEditNextCompilationTemplateGroup({
      id,
      lockedTemplate,
      onSuccess,
    });
  const { append, remove } = useFieldArray({
    control: form.control,
    name: 'templates',
    keyName: 'fieldId',
  });
  const templates = useWatch({ control: form.control, name: 'templates' });
  const templateList = templates ?? [];
  const [selectedTemplateIndex, setSelectedTemplateIndex] = useState(0);
  const [activeView, setActiveView] = useState(
    CompilationTemplateEditorView.Configuration,
  );
  const allFormValues = useWatch({ control: form.control });

  useEffect(() => {
    if (selectedTemplateIndex > templateList.length - 1) {
      setSelectedTemplateIndex(Math.max(0, templateList.length - 1));
    }
  }, [selectedTemplateIndex, templateList.length]);

  const selectedKind = templateList[selectedTemplateIndex]?.kind;
  const templateName = templateList[selectedTemplateIndex]?.name;
  const isArtifacts = selectedKind === CompilationTemplateKind.Artifacts;
  const isOntology = selectedKind === CompilationTemplateKind.Ontology;

  // A model that was never saved has produced nothing, so the compiled-output
  // panel stays disabled until the form carries an id.
  const templateId = useWatch({
    control: form.control,
    name: `templates.${selectedTemplateIndex}.id`,
  });

  // The service rejects an ontology template whose cross-references do not
  // resolve, and that rejection arrives with nothing on screen (see the schema
  // refinement). Computing the same findings here is what lets the footer say
  // WHY the save is blocked instead of leaving a dead button.
  const entitySection = useWatch({
    control: form.control,
    name: `templates.${selectedTemplateIndex}.config.entity`,
  }) as OntologySection | undefined;
  const relationSection = useWatch({
    control: form.control,
    name: `templates.${selectedTemplateIndex}.config.relation`,
  }) as OntologySection | undefined;
  const ontologyIssues = useMemo(() => {
    if (!isOntology) {
      return [];
    }
    // A modeled-TBox template binds ontology_id and does not declare classes
    // on the template itself. The canvas validator only applies once the
    // template carries an entity declaration.
    if (!entitySection?.fields?.length) {
      return [];
    }
    return validateDraft(draftFromSections(entitySection, relationSection));
  }, [entitySection, relationSection, isOntology]);

  /**
   * Undo/redo over the two ontology sections.
   *
   * A snapshot stack keyed on the section value is enough because the canvas has
   * exactly two fields: a per-field history would have to know each field's merge
   * semantics, which promises more than "undo the last canvas edit". Artifacts
   * have their own editors and no history here, so the stack stays empty for them.
   */
  const historyRef = useRef<string[]>([]);
  const [historyCursor, setHistoryCursor] = useState(-1);
  const applyingHistory = useRef(false);

  const sectionsKey = useMemo(
    () => JSON.stringify({ entity: entitySection, relation: relationSection }),
    [entitySection, relationSection],
  );

  useEffect(() => {
    if (!isOntology) {
      historyRef.current = [];
      setHistoryCursor(-1);
      return;
    }
    if (applyingHistory.current) {
      // The change came from undo/redo itself; the stack already points at it.
      applyingHistory.current = false;
      return;
    }
    const stack = historyRef.current;
    if (stack.length === 0) {
      stack.push(sectionsKey);
      setHistoryCursor(0);
      return;
    }
    if (stack[stack.length - 1] === sectionsKey) return;
    // A new edit after an undo drops the branch that is no longer reachable.
    if (historyCursor < stack.length - 1) {
      stack.length = historyCursor + 1;
    }
    stack.push(sectionsKey);
    setHistoryCursor(stack.length - 1);
  }, [sectionsKey, isOntology, historyCursor]);

  const applySnapshot = useCallback(
    (index: number) => {
      const raw = historyRef.current[index];
      if (!raw) return;
      const snapshot = JSON.parse(raw) as {
        entity?: OntologySection;
        relation?: OntologySection;
      };
      applyingHistory.current = true;
      // The form's config is a discriminated union of every template kind, so a
      // concrete section is narrower than the field's type; the watched sections
      // are already asserted to OntologySection for the same reason.
      form.setValue(
        `templates.${selectedTemplateIndex}.config.entity`,
        snapshot.entity as never,
        { shouldDirty: true },
      );
      form.setValue(
        `templates.${selectedTemplateIndex}.config.relation`,
        snapshot.relation as never,
        { shouldDirty: true },
      );
      setHistoryCursor(index);
    },
    [form, selectedTemplateIndex],
  );

  const handleUndo = useCallback(
    () => applySnapshot(historyCursor - 1),
    [applySnapshot, historyCursor],
  );
  const handleRedo = useCallback(
    () => applySnapshot(historyCursor + 1),
    [applySnapshot, historyCursor],
  );

  // Reading `isDirty` subscribes the editor to the form's dirty state; the badge
  // has to appear the moment a field changes, not on the next unrelated render.
  const isDirty = form.formState.isDirty;

  const usedKinds = new Set(
    templateList.map((item) => item.kind).filter((kind) => Boolean(kind)),
  );
  const hasWiki = usedKinds.has(CompilationTemplateKind.Artifacts);
  const hasOtherKind = templateList.some(
    (item) => item.kind && item.kind !== CompilationTemplateKind.Artifacts,
  );
  const nextKind = hasWiki
    ? undefined
    : kindOptions.find((option) => {
        if (usedKinds.has(option.value)) {
          return false;
        }
        if (
          hasOtherKind &&
          option.value === CompilationTemplateKind.Artifacts
        ) {
          return false;
        }
        return true;
      });

  const handleSave = useMemo(
    () => form.handleSubmit(onSubmit),
    [form, onSubmit],
  );

  const handleSubmit = useCallback(
    (event: FormEvent<HTMLFormElement>) => {
      event.stopPropagation();
      handleSave(event);
    },
    [handleSave],
  );

  const handleSelectTemplate = useCallback(
    (event: MouseEvent<HTMLButtonElement>) => {
      const index = Number(event.currentTarget.dataset.index);
      if (Number.isInteger(index)) {
        setSelectedTemplateIndex(index);
      }
    },
    [],
  );

  const handleAddTemplate = useCallback(() => {
    if (!nextKind) {
      return;
    }
    const builtin = builtins.find((item) => item.kind === nextKind.value);
    if (!builtin) {
      return;
    }
    const current = form.getValues('templates') ?? [];
    append({
      name: unusedTemplateName(
        nextKind.label,
        current.map((item) => item.name),
      ),
      description: '',
      kind: nextKind.value,
      config: buildConfigFromBuiltin(builtin, nextKind.value),
    });
    setSelectedTemplateIndex(current.length);
  }, [append, builtins, form, nextKind]);

  const handleRemoveTemplate = useCallback(() => {
    const current = form.getValues('templates') ?? [];
    if (current.length <= 1) {
      return;
    }
    const nextIndex =
      selectedTemplateIndex >= current.length - 1
        ? selectedTemplateIndex - 1
        : selectedTemplateIndex;
    remove(selectedTemplateIndex);
    setSelectedTemplateIndex(nextIndex);
  }, [form, remove, selectedTemplateIndex]);

  return (
    <>
      {renderHeader?.({
        isOntology,
        templateId,
        canUndo: isOntology && historyCursor > 0,
        canRedo:
          isOntology &&
          historyCursor >= 0 &&
          historyCursor < historyRef.current.length - 1,
        onUndo: handleUndo,
        onRedo: handleRedo,
        isDirty,
      })}
      <Form {...form}>
        <form className="flex-1 min-h-0 flex flex-col" onSubmit={handleSubmit}>
          <div className="shrink-0 px-5 py-3 border-b border-border-button flex items-center gap-2 flex-wrap">
            {templateList.map((template, index) => (
              <Button
                key={template.id || `${template.kind}-${index}`}
                type="button"
                size="sm"
                variant={index === selectedTemplateIndex ? 'default' : 'outline'}
                data-index={index}
                onClick={handleSelectTemplate}
              >
                {template.name?.trim() ||
                  kindOptions.find((option) => option.value === template.kind)
                    ?.label ||
                  String(index + 1)}
              </Button>
            ))}
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={!nextKind}
              onClick={handleAddTemplate}
            >
              <Plus />
              {t('common.add')}
            </Button>
            <Button
              type="button"
              size="sm"
              variant="danger"
              className="ml-auto"
              disabled={templateList.length <= 1}
              onClick={handleRemoveTemplate}
            >
              {t('common.remove')}
            </Button>
          </div>

          <div className="flex min-h-0 flex-1">
            {!sidebarCollapsed && (
              <CompilationTemplateEditorSidebar
                activeView={activeView}
                templateName={templateName}
                onViewChange={setActiveView}
                onCollapse={onSidebarCollapse}
              />
            )}

            <section className="min-h-0 min-w-0 flex-1 pt-3">
              <PageFrame>
                <SettingsFormLayout
                  // The ontology editor's main view is a canvas: a 780px reading
                  // column leaves it a few hundred pixels wide once the graph's
                  // own rail and detail panel are laid out, so the model is
                  // mostly hidden behind them. Every other kind keeps the
                  // reading column.
                  contentClassName={isOntology ? 'max-w-none' : undefined}
                  actions={
                    <>
                      {ontologyIssues.length > 0 && (
                        <span className="mr-auto text-xs text-state-warning">
                          {t('knowledgeCompilation.ontologySaveBlocked', {
                            count: ontologyIssues.length,
                            defaultValue:
                              '{{count}} ontology problem(s) must be fixed first — the canvas lists them.',
                          })}
                        </span>
                      )}
                      <Button
                        type="button"
                        variant="outline"
                        onClick={onCancel}
                      >
                        {cancelText}
                      </Button>
                      {/* The save button carries the unsaved-changes dot: a button
                        with no state is indistinguishable from one already saved. */}
                      <Button
                        type="submit"
                        loading={isLoading}
                        disabled={ontologyIssues.length > 0}
                        className="relative"
                      >
                        {t('common.save')}
                        {isDirty && (
                          <span
                            className="absolute -top-1 -right-1 size-2 rounded-full bg-state-warning"
                            title={t('knowledgeCompilation.unsavedChanges', {
                              defaultValue: 'Unsaved changes',
                            })}
                          />
                        )}
                      </Button>
                    </>
                  }
                >
                  {activeView === CompilationTemplateEditorView.Json ? (
                    <JsonPreview value={allFormValues} />
                  ) : (
                    <TemplateConfiguration
                      key={selectedTemplateIndex}
                      form={form}
                      builtins={builtins}
                      kindOptions={kindOptions}
                      selectedTemplateIndex={selectedTemplateIndex}
                      templateSelectionDisabled={Boolean(lockedTemplate)}
                    >
                      {isArtifacts && (
                        <BlueprintSection
                          form={form}
                          selectedTemplateIndex={selectedTemplateIndex}
                          builtins={builtins}
                        />
                      )}
                    </TemplateConfiguration>
                  )}
                </SettingsFormLayout>
              </PageFrame>
            </section>
          </div>
        </form>
      </Form>
    </>
  );
}
